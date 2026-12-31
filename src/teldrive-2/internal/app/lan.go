package app

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/tgdrive/teldrive/v2/internal/authn"
	"github.com/tgdrive/teldrive/v2/internal/lanaccess"
)

const (
	// lanRequestPath is where another device asks for access. It is the only
	// endpoint in the application that answers without a session, because a
	// device asking for access has no session yet -- that is the whole point.
	lanRequestPath = "/api/lan/request"
	// lanRequestPrefix is where a waiting device collects its answer, keyed by
	// the request id it was given. That id is the only thing it has.
	lanRequestPrefix = "/api/lan/request/"
	// lanDevicesPath is the owner's view of the registry.
	lanDevicesPath = "/api/lan/devices"
	// lanDevicePrefix is approval, refusal and forgetting, keyed by device id.
	lanDevicePrefix = "/api/lan/devices/"
	// lanNetworkPath is the exposure switch. It is separate from the device
	// registry because it is a different decision: who may reach the port, and
	// whether the port is reachable at all.
	lanNetworkPath = "/api/lan/network"
	// lanLeavePath is how an approved device gives up its own access. The
	// credential is revoked server-side and the HttpOnly cookie is cleared, so
	// "log out" on a phone is the same act as revoking it from the computer.
	lanLeavePath = "/api/lan/leave"
	// lanPathPrefix is what the dispatcher matches; the handler then routes
	// internally, because these paths carry an id and cannot be exact literals.
	lanPathPrefix = "/api/lan/"
)

type lanConfig struct {
	store       *lanaccess.Store
	authService *authn.Service
	logger      *slog.Logger
	// boundToNetwork is whether this process is listening for the network, so
	// the page can say whether a change needs a restart.
	boundToNetwork bool
}

// lanHandler serves the local-network access requests.
//
// It sits outside the generated contract and, unusually, has two different
// audiences: devices that hold no session and are asking for one, and the owner
// deciding. Which is which is decided here rather than by the dispatcher.
type lanHandler struct {
	store  *lanaccess.Store
	auth   *authn.Service
	logger *slog.Logger
	// boundToNetwork is whether the running server is actually listening for the
	// network, which is what makes "restart required" an honest statement rather
	// than a guess.
	boundToNetwork bool
}

func newLANHandler(cfg lanConfig) (*lanHandler, error) {
	if cfg.store == nil || cfg.authService == nil {
		return nil, errors.New("lan handler requires the access registry and the auth service")
	}
	if cfg.logger == nil {
		cfg.logger = slog.Default()
	}
	return &lanHandler{
		store:          cfg.store,
		auth:           cfg.authService,
		logger:         cfg.logger,
		boundToNetwork: cfg.boundToNetwork,
	}, nil
}

func (h *lanHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == lanRequestPath:
		h.serveRequest(w, r)
	case strings.HasPrefix(r.URL.Path, lanRequestPrefix):
		h.serveClaim(w, r)
	case r.URL.Path == lanNetworkPath:
		h.serveNetwork(w, r)
	case r.URL.Path == lanLeavePath:
		h.serveLeave(w, r)
	case r.URL.Path == lanDevicesPath:
		h.serveDevices(w, r)
	case strings.HasPrefix(r.URL.Path, lanDevicePrefix):
		h.serveDevice(w, r)
	default:
		writeJSONMessage(w, http.StatusNotFound, "not_found", "Unknown local-network endpoint.")
	}
}

func (h *lanHandler) serveLeave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSONMessage(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use POST.")
		return
	}
	deviceID := ""
	for _, credential := range deviceCredentials(r) {
		if device, ok := h.store.Authenticate(credential); ok {
			deviceID = device.ID
			break
		}
	}
	if deviceID != "" {
		if _, err := h.store.Revoke(deviceID); err != nil {
			h.logger.Error("lan.leave_failed", "error", err)
			writeJSONMessage(w, http.StatusInternalServerError, "leave_failed", err.Error())
			return
		}
		h.logger.Info("lan.device_left", "device", deviceID)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     deviceCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(1, 0).UTC(),
		HttpOnly: true,
		Secure:   requestIsSecure(r),
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"left": true})
}

type lanRequestResponse struct {
	ID    string `json:"id"`
	State string `json:"state"`
	// Message is shown by the requesting device, which is the only place the
	// person waiting for an answer is looking.
	Message string `json:"message"`
}

// serveRequest records a device asking for access.
//
// It is reachable by anything that can reach the port, which is deliberate: a
// device that cannot ask cannot be approved. What protects the machine is that
// asking grants nothing. The address is taken from the connection rather than
// the body, because the approval screen shows it and a client must not be able
// to write its own alibi.
func (h *lanHandler) serveRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSONMessage(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use POST.")
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if r.Body != nil {
		// A device that sends nothing still gets to ask; it is the name that is
		// optional, not the request.
		_ = json.NewDecoder(io.LimitReader(r.Body, configBodyLimit)).Decode(&body)
	}
	address := remoteHost(r)
	device, err := h.store.Request(body.Name, address)
	if err != nil {
		switch {
		case errors.Is(err, lanaccess.ErrTooManyPending):
			writeJSONMessage(w, http.StatusTooManyRequests, "too_many_requests",
				"Too many devices are already waiting. Ask the person at the drive to answer them first.")
		case errors.Is(err, lanaccess.ErrTooManyDevices):
			writeJSONMessage(w, http.StatusTooManyRequests, "too_many_devices",
				"This drive already knows as many devices as it will keep.")
		default:
			h.logger.Error("lan.request_failed", "error", err)
			writeJSONMessage(w, http.StatusInternalServerError, "request_failed", err.Error())
		}
		return
	}
	writeJSON(w, http.StatusAccepted, lanRequestResponse{
		ID:      device.ID,
		State:   string(device.State),
		Message: "Ask the person at the drive to approve this device.",
	})
}

type lanClaimResponse struct {
	State string `json:"state"`
	// Token is the credential, returned exactly once, on the first poll after
	// approval. The device stores it and uses it as its password from then on.
	Token string `json:"token,omitempty"`
}

// serveClaim lets a waiting device collect its answer.
func (h *lanHandler) serveClaim(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeJSONMessage(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET.")
		return
	}
	id := strings.TrimPrefix(r.URL.Path, lanRequestPrefix)
	if strings.TrimSpace(id) == "" || strings.Contains(id, "/") {
		writeJSONMessage(w, http.StatusNotFound, "not_found", "Unknown request.")
		return
	}
	device, token, claimed, err := h.store.Claim(id)
	if err != nil {
		switch {
		case errors.Is(err, lanaccess.ErrDenied):
			writeJSON(w, http.StatusOK, lanClaimResponse{State: string(lanaccess.StateDenied)})
		case errors.Is(err, lanaccess.ErrNotFound):
			// A request that expired, or an id that never existed. The device is
			// told to start again rather than left polling forever.
			writeJSONMessage(w, http.StatusNotFound, "not_found",
				"This request is no longer waiting. Ask again from the drive's page.")
		default:
			h.logger.Error("lan.claim_failed", "error", err)
			writeJSONMessage(w, http.StatusInternalServerError, "claim_failed", err.Error())
		}
		return
	}
	response := lanClaimResponse{State: string(device.State)}
	if claimed {
		response.Token = token
		// The phone uses the header for its explicit API calls and this HttpOnly
		// cookie for browser-native media, downloads and PWA fetches. Approval is
		// therefore one login for the entire backend, not just the JSON client.
		setDeviceCookie(w, r, token)
	}
	writeJSON(w, http.StatusOK, response)
}

type lanDevicesResponse struct {
	Devices []lanaccess.Public `json:"devices"`
	Pending []lanaccess.Public `json:"pending"`
	// NetworkEnabled is whether the drive is meant to be reachable from the
	// local network. It is read at startup, so a change takes effect when the
	// service is restarted, and RestartRequired says so plainly rather than
	// leaving the page to imply an immediacy it does not have.
	NetworkEnabled  bool `json:"networkEnabled"`
	RestartRequired bool `json:"restartRequired"`
	// RequestPath and PollPath are what a device needs to ask and to collect its
	// answer, so the page that explains the flow cannot disagree with the server
	// about where they are.
	RequestPath string `json:"requestPath"`
	PollPath    string `json:"pollPath"`
}

// serveNetwork reads and changes whether the drive is reachable from the network.
func (h *lanHandler) serveNetwork(w http.ResponseWriter, r *http.Request) {
	if _, ok := authorizeManager(w, r, h.auth,
		"Only an instance owner or administrator can change network access.", h.store); !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, h.devicesResponse())
	case http.MethodPost:
		var body struct {
			Enabled *bool `json:"enabled"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, configBodyLimit)).Decode(&body); err != nil || body.Enabled == nil {
			writeJSONMessage(w, http.StatusBadRequest, "invalid_request",
				`Expected a JSON body of the form {"enabled": true|false}.`)
			return
		}
		if err := h.store.SetNetworkEnabled(*body.Enabled); err != nil {
			h.logger.Error("lan.network_write_failed", "error", err)
			writeJSONMessage(w, http.StatusInternalServerError, "write_failed", err.Error())
			return
		}
		// Turning this on is the moment the drive stops being local-only, so it
		// is logged at warn rather than info.
		h.logger.Warn("lan.network_changed", "enabled", *body.Enabled,
			"detail", "takes effect at the next start")
		writeJSON(w, http.StatusOK, h.devicesResponse())
	default:
		w.Header().Set("Allow", "GET, POST")
		writeJSONMessage(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET or POST.")
	}
}

// serveDevices is the owner's view: everything waiting, and everything decided.
func (h *lanHandler) serveDevices(w http.ResponseWriter, r *http.Request) {
	if _, ok := authorizeManager(w, r, h.auth,
		"Only an instance owner or administrator can manage local-network access.", h.store); !ok {
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeJSONMessage(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET.")
		return
	}
	writeJSON(w, http.StatusOK, h.devicesResponse())
}

// devicesResponse is the owner's view, shared by every endpoint that changes it
// so the page never has to guess what happened.
func (h *lanHandler) devicesResponse() lanDevicesResponse {
	enabled := h.store.NetworkEnabled()
	return lanDevicesResponse{
		Devices:         h.store.Devices(),
		Pending:         h.store.Pending(),
		NetworkEnabled:  enabled,
		RestartRequired: h.boundToNetwork != enabled,
		RequestPath:     lanRequestPath,
		PollPath:        lanRequestPrefix,
	}
}

// serveDevice approves, refuses or forgets one device.
func (h *lanHandler) serveDevice(w http.ResponseWriter, r *http.Request) {
	approverID, ok := authorizeManager(w, r, h.auth,
		"Only an instance owner or administrator can manage local-network access.", h.store)
	if !ok {
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, lanDevicePrefix)
	id, action, _ := strings.Cut(rest, "/")
	if strings.TrimSpace(id) == "" {
		writeJSONMessage(w, http.StatusNotFound, "not_found", "Unknown device.")
		return
	}
	switch {
	case r.Method == http.MethodPost && action == "approve":
		// The approving account is whose session the device will borrow, so it
		// is recorded here rather than looked up later.
		if _, err := h.store.Approve(id, approverID); err != nil {
			h.writeDeviceError(w, err)
			return
		}
		h.logger.Info("lan.approved", "device", id, "owner", approverID)
	case r.Method == http.MethodPost && action == "deny":
		if _, err := h.store.Deny(id); err != nil {
			h.writeDeviceError(w, err)
			return
		}
		h.logger.Info("lan.denied", "device", id)
	case r.Method == http.MethodDelete && action == "":
		if err := h.store.Forget(id); err != nil {
			h.writeDeviceError(w, err)
			return
		}
	case action != "":
		writeJSONMessage(w, http.StatusNotFound, "not_found", "Unknown local-network action.")
		return
	default:
		w.Header().Set("Allow", "POST, DELETE")
		writeJSONMessage(w, http.StatusMethodNotAllowed, "method_not_allowed",
			"Use POST /approve, POST /deny or DELETE.")
		return
	}
	writeJSON(w, http.StatusOK, h.devicesResponse())
}

func (h *lanHandler) writeDeviceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, lanaccess.ErrNotFound):
		writeJSONMessage(w, http.StatusNotFound, "not_found", "That device is not in the registry.")
	case errors.Is(err, lanaccess.ErrNotPending):
		writeJSONMessage(w, http.StatusConflict, "already_answered",
			"That request has already been answered. Revoke the device or forget it to change the decision.")
	default:
		h.logger.Error("lan.device_failed", "error", err)
		writeJSONMessage(w, http.StatusInternalServerError, "device_failed", err.Error())
	}
}

// remoteHost is the address the request actually came from, without its port.
// It is taken from the connection rather than from anything the client sent:
// the approval screen shows this, and a device must not be able to describe
// itself as something else.
func remoteHost(r *http.Request) string {
	if r == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		return strings.TrimSpace(r.RemoteAddr)
	}
	return host
}

// lanPollHint is how long a waiting device should wait between polls. It is
// reported so the page and the server agree on a pace.
const lanPollHint = 2 * time.Second
