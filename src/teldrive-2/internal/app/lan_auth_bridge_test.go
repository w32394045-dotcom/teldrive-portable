package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGuardAcceptsDeviceCookie(t *testing.T) {
	guard, _, secret := guardWithDevice(t)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	request.RemoteAddr = "192.168.1.50:4000"
	request.AddCookie(&http.Cookie{Name: deviceCookieName, Value: secret})
	recorder := httptest.NewRecorder()
	guard.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("cookie-authenticated media request = %d, want 200 (body %s)", recorder.Code, recorder.Body)
	}
}

func TestAPIDeviceCredentialBridgesHeaderAndCookie(t *testing.T) {
	_, store, secret := guardWithDevice(t)
	for name, build := range map[string]func() *http.Request{
		"header": func() *http.Request {
			r := httptest.NewRequest(http.MethodGet, "/v1/files/x/content/movie.mp4", nil)
			r.Header.Set(deviceHeader, secret)
			return r
		},
		"cookie": func() *http.Request {
			r := httptest.NewRequest(http.MethodGet, "/v1/files/x/content/movie.mp4", nil)
			r.AddCookie(&http.Cookie{Name: deviceCookieName, Value: secret})
			return r
		},
	} {
		t.Run(name, func(t *testing.T) {
			var seen string
			handler := apiDeviceCredential(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				seen = r.Header.Get("X-Api-Key")
			}), store)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, build())
			if seen != secret {
				t.Fatalf("generated API saw X-Api-Key %q, want the device credential", seen)
			}
		})
	}
}

func TestAPIDeviceCredentialBootstrapsCookieForLegacyClients(t *testing.T) {
	_, store, secret := guardWithDevice(t)
	handler := apiDeviceCredential(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), store)
	request := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	request.Header.Set(deviceHeader, secret)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	cookies := recorder.Result().Cookies()
	found := false
	for _, cookie := range cookies {
		if cookie.Name == deviceCookieName {
			found = cookie.Value == secret && cookie.HttpOnly && cookie.SameSite == http.SameSiteLaxMode
		}
	}
	if !found {
		t.Fatalf("response did not bootstrap the HttpOnly device cookie: %v", recorder.Header().Values("Set-Cookie"))
	}
}

func TestAuthorizeManagerAcceptsApprovedDevice(t *testing.T) {
	_, store, secret := guardWithDevice(t)
	request := httptest.NewRequest(http.MethodGet, "/api/system/webdav-config", nil)
	request.Header.Set(deviceHeader, secret)
	recorder := httptest.NewRecorder()
	userID, ok := authorizeManager(recorder, request, nil, "forbidden", store)
	if !ok || userID != 42 {
		t.Fatalf("authorizeManager = (%d, %v), want the approving owner 42", userID, ok)
	}
}

func TestAPIDeviceCredentialLeavesRealAPIKeyAlone(t *testing.T) {
	_, store, _ := guardWithDevice(t)
	var seen string
	handler := apiDeviceCredential(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = r.Header.Get("X-Api-Key")
	}), store)
	request := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	request.Header.Set("X-Api-Key", "tdk_real_api_key")
	handler.ServeHTTP(httptest.NewRecorder(), request)
	if seen != "tdk_real_api_key" {
		t.Fatalf("real API key was replaced by %q", seen)
	}
}

func TestDeviceSessionCookieBridgePresentsLegacyCookie(t *testing.T) {
	_, store, secret := guardWithDevice(t)
	var seen string
	handler := deviceSessionCookieBridge(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie(accessCookieName); err == nil {
			seen = cookie.Value
		}
	}), store)
	request := httptest.NewRequest(http.MethodGet, "/api/webdav-config", nil)
	request.AddCookie(&http.Cookie{Name: deviceCookieName, Value: secret})
	handler.ServeHTTP(httptest.NewRecorder(), request)
	if seen != secret {
		t.Fatalf("legacy handler saw access cookie %q, want device credential", seen)
	}
}
