package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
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
	// lanCAPath serves the private CA certificate a phone installs once before
	// opening the trusted HTTPS origin used by the installable PWA.
	lanCAPath = "/api/lan/ca.crt"
	// lanSetupPath is a small mobile-friendly first-run page: download/install
	// the CA, then open HTTPS. It is served over HTTP because the trust does not
	// exist yet.
	lanSetupPath = "/api/lan/setup"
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
	dataDir        string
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
	dataDir        string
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
		dataDir:        cfg.dataDir,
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
	case r.URL.Path == lanCAPath:
		h.serveCA(w, r)
	case r.URL.Path == lanSetupPath:
		h.serveSetup(w, r)
	case r.URL.Path == lanDevicesPath:
		h.serveDevices(w, r)
	case strings.HasPrefix(r.URL.Path, lanDevicePrefix):
		h.serveDevice(w, r)
	default:
		writeJSONMessage(w, http.StatusNotFound, "not_found", "Unknown local-network endpoint.")
	}
}

func (h *lanHandler) serveCA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeJSONMessage(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET.")
		return
	}
	content, err := os.ReadFile(filepath.Join(h.dataDir, "tls", "ca.crt"))
	if err != nil {
		writeJSONMessage(w, http.StatusNotFound, "not_found",
			"The LAN certificate has not been generated yet. Enable network access and restart Teldrive.")
		return
	}
	w.Header().Set("Content-Type", "application/x-x509-ca-cert")
	w.Header().Set("Content-Disposition", `attachment; filename="Teldrive-Local-CA.crt"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(content)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(content)
	}
}

func (h *lanHandler) serveSetup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeJSONMessage(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET.")
		return
	}
	pwaURL := html.EscapeString(lanPWAURL(h.store))
	action := `<p class="warn">HTTPS 还没有启动。请确认电脑端已经打开「允许局域网访问」，并且重启过一次 Teldrive。</p>`
	if pwaURL != "" {
		action = `<a class="button primary" href="` + pwaURL + `">打开 Teldrive（HTTPS）</a>
<p class="hint">打开后按页面提示点一次“申请访问”，在电脑端批准即可。之后在浏览器菜单选择“安装应用 / 添加到主屏幕”。</p>`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover"><title>Teldrive 手机安装引导</title>
<style>
:root{color-scheme:dark}*{box-sizing:border-box}body{margin:0;min-height:100dvh;padding:24px 16px;background:radial-gradient(circle at 50% 10%,#142544,#0b1220 60%);color:#f4f6fb;font-family:system-ui,-apple-system,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif}
main{width:min(100%,560px);margin:0 auto;padding:26px 22px;border:1px solid rgba(255,255,255,.1);border-radius:24px;background:rgba(19,27,42,.9);box-shadow:0 24px 60px rgba(0,0,0,.35)}
h1{font-size:22px;margin:0 0 8px}p{font-size:14px;line-height:1.65;color:#b7c4d8}.step{padding:16px 0;border-top:1px solid rgba(255,255,255,.08)}.step:first-of-type{border-top:0;padding-top:0}
.num{display:inline-grid;place-items:center;width:24px;height:24px;border-radius:50%;background:#4f7cff;color:white;font-size:13px;font-weight:700;margin-right:8px}
.button{display:block;text-align:center;margin-top:12px;padding:13px 16px;border-radius:12px;background:rgba(255,255,255,.1);color:#fff;text-decoration:none;font-weight:600}.button.primary{background:#4f7cff}
.hint{font-size:12px;color:#8fa2bd;margin-top:8px}.warn{padding:12px;border-radius:12px;background:rgba(245,158,11,.12);color:#fbbf24}
code{background:rgba(255,255,255,.08);padding:2px 6px;border-radius:6px;word-break:break-all}
</style></head><body><main>
<h1>在手机上安装 Teldrive</h1>
<p>只需配置一次。下面的证书由这台电脑生成，只用于在同一个 Wi-Fi 里访问 Teldrive。请只在自己的电脑上使用。</p>
<div class="step"><p><span class="num">1</span><strong>下载并安装本机证书</strong></p>
<a class="button" href="/api/lan/ca.crt" download="Teldrive-Local-CA.crt">下载 Teldrive 证书</a>
<p class="hint"><strong>Android：</strong>下载后打开手机「设置 → 安全 / 隐私 → 加密与凭据 → 安装证书 → CA 证书 → 仍然安装」，选择刚下载的 <code>Teldrive-Local-CA.crt</code>（通常在“下载”里）。不同品牌菜单名称略有不同，可在设置里搜索“证书”。</p>
<p class="hint"><strong>iPhone / iPad：</strong>下载后打开「设置 → 已下载描述文件 → 安装」，再到「设置 → 通用 → 关于本机 → 证书信任设置」打开对 Teldrive Local CA 的完全信任。</p></div>
<div class="step"><p><span class="num">2</span><strong>打开 HTTPS 版 Teldrive</strong></p>`+action+`</div>
<div class="step"><p><span class="num">3</span><strong>安装到主屏幕</strong></p>
<p class="hint">证书安装完成后，用浏览器打开上面的 HTTPS 地址。在账户页「将 Teldrive 安装为应用」里点安装，或从浏览器菜单选择“安装应用 / 添加到主屏幕”。</p></div>
</main></body></html>`)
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
