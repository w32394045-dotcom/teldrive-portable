package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/tgdrive/teldrive/v2/internal/authn"
	"github.com/tgdrive/teldrive/v2/internal/catalog"
	"github.com/tgdrive/teldrive/v2/internal/db/sqlcgen"
	"github.com/tgdrive/teldrive/v2/internal/lanaccess"
	"github.com/tgdrive/teldrive/v2/internal/streamlinks"
	"github.com/tgdrive/teldrive/v2/internal/transfer"
)

const (
	externalPlaybackPrefix       = "/api/external-playback/"
	externalPlaybackSettingsPath = "/api/external-playback/settings"
	externalPlaybackLinksPath    = "/api/external-playback/links"
	externalStreamPrefix         = "/s/"
)

type externalPlaybackConfig struct {
	authService *authn.Service
	devices     *lanaccess.Store
	lan         *lanaccess.Store
	links       *streamlinks.Store
	catalog     *catalog.Service
	downloader  *transfer.Downloader
	address     string
	logger      *slog.Logger
}

type externalPlaybackHandler struct {
	auth       *authn.Service
	devices    *lanaccess.Store
	lan        *lanaccess.Store
	links      *streamlinks.Store
	catalog    externalPlaybackCatalog
	downloader externalPlaybackDownloader
	address    string
	logger     *slog.Logger
	now        func() time.Time

	activeMu sync.Mutex
	active   map[uint64]externalActiveStream
	nextID   uint64
}

type externalPlaybackCatalog interface {
	Get(context.Context, int64, uuid.UUID) (*sqlcgen.File, error)
	Parts(context.Context, int64, uuid.UUID) ([]*sqlcgen.FilePart, error)
}

type externalPlaybackDownloader interface {
	Open(context.Context, transfer.DownloadRequest) (*transfer.Download, error)
}

type externalActiveStream struct {
	fileID string
	cancel context.CancelFunc
}

func newExternalPlaybackHandler(config externalPlaybackConfig) (*externalPlaybackHandler, error) {
	if config.links == nil || config.catalog == nil || config.downloader == nil {
		return nil, errors.New("the external playback handler requires links, catalog and downloader")
	}
	if config.logger == nil {
		config.logger = slog.Default()
	}
	return &externalPlaybackHandler{
		auth: config.authService, devices: config.devices, lan: config.lan, links: config.links,
		catalog: config.catalog, downloader: config.downloader, address: config.address,
		logger: config.logger, now: time.Now, active: map[uint64]externalActiveStream{},
	}, nil
}

type externalSettingsResponse struct {
	DefaultDurationSeconds int64  `json:"defaultDurationSeconds"`
	Protocol               string `json:"protocol"`
	HTTPSAvailable         bool   `json:"httpsAvailable"`
}

type externalLinkResponse struct {
	FileID    string     `json:"fileId"`
	Name      string     `json:"name"`
	URL       string     `json:"url"`
	Protocol  string     `json:"protocol"`
	Code      string     `json:"code"`
	CreatedAt time.Time  `json:"createdAt"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	Unlimited bool       `json:"unlimited"`
}

func (h *externalPlaybackHandler) settingsResponse() externalSettingsResponse {
	settings := h.links.Settings()
	return externalSettingsResponse{
		DefaultDurationSeconds: settings.DefaultDurationSeconds,
		Protocol:               settings.Protocol,
		HTTPSAvailable:         h.httpsAvailable(),
	}
}

func (h *externalPlaybackHandler) httpsAvailable() bool {
	return h.lan != nil && h.lan.HTTPSRunning() && lanPWAURL(h.lan) != ""
}

// ServeHTTP is the owner-authenticated management surface. The public /s/
// handler is ServeStream.
func (h *externalPlaybackHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	userID, ok := authorizeManager(w, r, h.auth,
		"Only an instance owner or administrator can manage external playback.", h.lan)
	if !ok {
		return
	}
	switch {
	case r.URL.Path == externalPlaybackSettingsPath:
		h.serveSettings(w, r)
	case r.URL.Path == externalPlaybackLinksPath:
		h.serveLinks(w, r, userID)
	case strings.HasPrefix(r.URL.Path, externalPlaybackLinksPath+"/"):
		h.serveLink(w, r, userID)
	default:
		writeJSONMessage(w, http.StatusNotFound, "not_found", "Unknown external playback endpoint.")
	}
}

func (h *externalPlaybackHandler) serveSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, h.settingsResponse())
	case http.MethodPut:
		var body struct {
			DefaultDurationSeconds int64  `json:"defaultDurationSeconds"`
			Protocol               string `json:"protocol"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&body); err != nil {
			writeJSONMessage(w, http.StatusBadRequest, "invalid_request", "The external playback settings could not be read.")
			return
		}
		if !validExternalDuration(body.DefaultDurationSeconds) {
			writeJSONMessage(w, http.StatusUnprocessableEntity, "invalid_duration", "Duration must be between 1 minute and 365 days, or unlimited.")
			return
		}
		protocol := strings.ToLower(strings.TrimSpace(body.Protocol))
		if protocol != streamlinks.ProtocolHTTP && protocol != streamlinks.ProtocolHTTPS {
			writeJSONMessage(w, http.StatusUnprocessableEntity, "invalid_protocol", `Protocol must be "http" or "https".`)
			return
		}
		if protocol == streamlinks.ProtocolHTTPS && !h.httpsAvailable() {
			writeJSONMessage(w, http.StatusUnprocessableEntity, "https_unavailable", "HTTPS is not running. Enable local network HTTPS first.")
			return
		}
		if err := h.links.SetSettings(streamlinks.Settings{DefaultDurationSeconds: body.DefaultDurationSeconds, Protocol: protocol}); err != nil {
			h.logger.Error("external_playback.settings_save_failed", "error", err)
			writeJSONMessage(w, http.StatusInternalServerError, "save_failed", "The external playback settings could not be saved.")
			return
		}
		writeJSON(w, http.StatusOK, h.settingsResponse())
	default:
		w.Header().Set("Allow", "GET, PUT")
		writeJSONMessage(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET or PUT.")
	}
}

func validExternalDuration(seconds int64) bool {
	return seconds == streamlinks.UnlimitedSeconds ||
		(seconds >= streamlinks.MinFiniteSeconds && seconds <= streamlinks.MaxFiniteSeconds)
}

func (h *externalPlaybackHandler) serveLinks(w http.ResponseWriter, r *http.Request, userID int64) {
	switch r.Method {
	case http.MethodGet:
		items := make([]externalLinkResponse, 0)
		for _, grant := range h.links.List(h.now()) {
			if grant.UserID != userID {
				continue
			}
			item, ok := h.linkResponse(r.Context(), grant)
			if !ok {
				continue
			}
			items = append(items, item)
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		var body struct {
			FileID string `json:"fileId"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&body); err != nil {
			writeJSONMessage(w, http.StatusBadRequest, "invalid_request", "The file request could not be read.")
			return
		}
		fileID, err := uuid.Parse(strings.TrimSpace(body.FileID))
		if err != nil {
			writeJSONMessage(w, http.StatusUnprocessableEntity, "invalid_file", "fileId is not a file id.")
			return
		}
		file, err := h.catalog.Get(r.Context(), userID, fileID)
		if err != nil || file == nil || file.Kind != sqlcgen.FileKindFile || file.Status != sqlcgen.FileStatusActive {
			writeJSONMessage(w, http.StatusNotFound, "not_found", "File not found.")
			return
		}
		settings := h.links.Settings()
		if settings.Protocol == streamlinks.ProtocolHTTPS && !h.httpsAvailable() {
			writeJSONMessage(w, http.StatusConflict, "https_unavailable", "HTTPS is not running. Enable local network HTTPS first.")
			return
		}
		grant, err := h.links.Open(fileID.String(), userID, settings.DefaultDurationSeconds, settings.Protocol, h.now())
		if err != nil {
			h.writeLinkError(w, err)
			return
		}
		item, ok := h.linkResponse(r.Context(), grant)
		if !ok {
			writeJSONMessage(w, http.StatusNotFound, "not_found", "File not found.")
			return
		}
		writeJSON(w, http.StatusCreated, item)
	case http.MethodDelete:
		count, err := h.links.RevokeAll()
		if err != nil {
			h.logger.Error("external_playback.revoke_all_failed", "error", err)
			writeJSONMessage(w, http.StatusInternalServerError, "save_failed", "The external playback channels could not be closed.")
			return
		}
		h.cancelAllStreams()
		writeJSON(w, http.StatusOK, map[string]any{"closed": count})
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		writeJSONMessage(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET, POST or DELETE.")
	}
}

func (h *externalPlaybackHandler) serveLink(w http.ResponseWriter, r *http.Request, userID int64) {
	rest := strings.TrimPrefix(r.URL.Path, externalPlaybackLinksPath+"/")
	segments := strings.Split(strings.Trim(rest, "/"), "/")
	if len(segments) == 0 || segments[0] == "" {
		writeJSONMessage(w, http.StatusNotFound, "not_found", "External playback channel not found.")
		return
	}
	fileID, err := uuid.Parse(segments[0])
	if err != nil {
		writeJSONMessage(w, http.StatusNotFound, "not_found", "External playback channel not found.")
		return
	}
	grant, active := h.links.Get(fileID.String(), h.now())
	if active && grant.UserID != userID {
		active = false
	}
	if len(segments) == 2 && segments[1] == "extend" {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			writeJSONMessage(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use POST.")
			return
		}
		if !active {
			writeJSONMessage(w, http.StatusNotFound, "not_found", "External playback channel not found.")
			return
		}
		var body struct {
			DurationSeconds int64 `json:"durationSeconds"`
			Unlimited       bool  `json:"unlimited"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&body); err != nil {
			writeJSONMessage(w, http.StatusBadRequest, "invalid_request", "The extension request could not be read.")
			return
		}
		if !body.Unlimited && !validExternalDuration(body.DurationSeconds) {
			writeJSONMessage(w, http.StatusUnprocessableEntity, "invalid_duration", "Duration must be between 1 minute and 365 days, or unlimited.")
			return
		}
		updated, err := h.links.Extend(fileID.String(), body.DurationSeconds, body.Unlimited, h.now())
		if err != nil {
			h.writeLinkError(w, err)
			return
		}
		item, ok := h.linkResponse(r.Context(), updated)
		if !ok {
			writeJSONMessage(w, http.StatusNotFound, "not_found", "File not found.")
			return
		}
		writeJSON(w, http.StatusOK, item)
		return
	}
	if len(segments) != 1 {
		writeJSONMessage(w, http.StatusNotFound, "not_found", "External playback channel not found.")
		return
	}
	if r.Method == http.MethodDelete {
		if active {
			if _, err := h.links.Revoke(fileID.String()); err != nil {
				h.logger.Error("external_playback.revoke_failed", "error", err, "file_id", fileID.String())
				writeJSONMessage(w, http.StatusInternalServerError, "save_failed", "The external playback channel could not be closed.")
				return
			}
			h.cancelFileStreams(fileID.String())
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method == http.MethodGet {
		if !active {
			writeJSONMessage(w, http.StatusNotFound, "not_found", "External playback channel not found.")
			return
		}
		item, ok := h.linkResponse(r.Context(), grant)
		if !ok {
			writeJSONMessage(w, http.StatusNotFound, "not_found", "File not found.")
			return
		}
		writeJSON(w, http.StatusOK, item)
		return
	}
	w.Header().Set("Allow", "GET, DELETE")
	writeJSONMessage(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET or DELETE.")
}

func (h *externalPlaybackHandler) writeLinkError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, streamlinks.ErrNotFound):
		writeJSONMessage(w, http.StatusNotFound, "not_found", "External playback channel not found.")
	case errors.Is(err, streamlinks.ErrUnlimited):
		writeJSONMessage(w, http.StatusConflict, "already_unlimited", "This channel never expires.")
	case errors.Is(err, streamlinks.ErrInvalidSeconds):
		writeJSONMessage(w, http.StatusUnprocessableEntity, "invalid_duration", "Duration must be between 1 minute and 365 days.")
	default:
		h.logger.Error("external_playback.update_failed", "error", err)
		writeJSONMessage(w, http.StatusInternalServerError, "save_failed", "The external playback channel could not be updated.")
	}
}

func (h *externalPlaybackHandler) linkResponse(ctx context.Context, grant streamlinks.Grant) (externalLinkResponse, bool) {
	fileID, err := uuid.Parse(grant.FileID)
	if err != nil {
		return externalLinkResponse{}, false
	}
	file, err := h.catalog.Get(ctx, grant.UserID, fileID)
	if err != nil || file == nil || file.Kind != sqlcgen.FileKindFile || file.Status != sqlcgen.FileStatusActive {
		return externalLinkResponse{}, false
	}
	streamURL, ok := h.streamURL(grant.Protocol, grant.Code, file.Name)
	if !ok {
		return externalLinkResponse{}, false
	}
	return externalLinkResponse{
		FileID: grant.FileID, Name: file.Name, URL: streamURL, Protocol: grant.Protocol,
		Code: grant.Code, CreatedAt: grant.CreatedAt, ExpiresAt: grant.ExpiresAt, Unlimited: grant.Unlimited(),
	}, true
}

func (h *externalPlaybackHandler) baseURL(protocol string) (string, bool) {
	if protocol == streamlinks.ProtocolHTTPS {
		if value := lanPWAURL(h.lan); value != "" {
			return strings.TrimSuffix(value, "/"), true
		}
		if h.lan != nil && h.lan.HTTPSPort() > 0 {
			if ip := localIPv4(interfaceIPv4s()); ip != "" {
				return "https://" + net.JoinHostPort(ip, strconv.Itoa(h.lan.HTTPSPort())), true
			}
		}
		return "", false
	}
	if h.lan != nil && h.lan.NetworkEnabled() {
		if value := networkURLFor(h.address, interfaceIPv4s()); value != "" {
			return strings.TrimSuffix(value, "/"), true
		}
	}
	if host, _, err := net.SplitHostPort(strings.TrimSpace(h.address)); err == nil &&
		host != "" && !isWildcardHost(host) && !isLoopbackHost(host) {
		if value := networkURLFor(h.address, nil); value != "" {
			return strings.TrimSuffix(value, "/"), true
		}
	}
	return strings.TrimSuffix(siteURL(h.address), "/"), true
}

func (h *externalPlaybackHandler) streamURL(protocol, code, name string) (string, bool) {
	base, ok := h.baseURL(protocol)
	if !ok {
		return "", false
	}
	if strings.TrimSpace(name) == "" {
		name = "file"
	}
	return base + externalStreamPrefix + code + "/" + url.PathEscape(name), true
}

func (h *externalPlaybackHandler) registerStream(fileID string, cancel context.CancelFunc) uint64 {
	h.activeMu.Lock()
	defer h.activeMu.Unlock()
	h.nextID++
	id := h.nextID
	if h.active == nil {
		h.active = map[uint64]externalActiveStream{}
	}
	h.active[id] = externalActiveStream{fileID: fileID, cancel: cancel}
	return id
}

func (h *externalPlaybackHandler) unregisterStream(id uint64) {
	h.activeMu.Lock()
	delete(h.active, id)
	h.activeMu.Unlock()
}

func (h *externalPlaybackHandler) cancelFileStreams(fileID string) {
	h.activeMu.Lock()
	cancels := make([]context.CancelFunc, 0)
	for _, entry := range h.active {
		if entry.fileID == fileID {
			cancels = append(cancels, entry.cancel)
		}
	}
	h.activeMu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (h *externalPlaybackHandler) cancelAllStreams() {
	h.activeMu.Lock()
	cancels := make([]context.CancelFunc, 0, len(h.active))
	for _, entry := range h.active {
		cancels = append(cancels, entry.cancel)
	}
	h.activeMu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

// watchGrant ends an active HTTP response when the channel expires or is
// closed. Extending a channel while it is playing makes this watcher reschedule
// instead of cutting the stream at the old deadline.
func (h *externalPlaybackHandler) watchGrant(ctx context.Context, fileID string, cancel context.CancelFunc) {
	for {
		grant, ok := h.links.Get(fileID, h.now())
		if !ok {
			cancel()
			return
		}
		if grant.Unlimited() {
			<-ctx.Done()
			return
		}
		wait := time.Until(*grant.ExpiresAt)
		if wait <= 0 {
			cancel()
			return
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// ServeStream is the capability URL an external player opens. No browser
// cookie or API key is involved: the unguessable code plus the server-side
// grant decide whether this one file is readable right now.
func (h *externalPlaybackHandler) ServeStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeJSONMessage(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET or HEAD.")
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, externalStreamPrefix)
	code := rest
	if slash := strings.IndexByte(rest, '/'); slash >= 0 {
		code = rest[:slash]
	}
	grant, ok := h.links.Resolve(code, h.now())
	if !ok {
		writeJSONMessage(w, http.StatusNotFound, "stream_not_found", "This external playback link is closed or unavailable.")
		return
	}
	fileID, err := uuid.Parse(grant.FileID)
	if err != nil {
		writeJSONMessage(w, http.StatusNotFound, "stream_not_found", "This external playback link is closed or unavailable.")
		return
	}
	file, err := h.catalog.Get(r.Context(), grant.UserID, fileID)
	if err != nil || file == nil || file.Kind != sqlcgen.FileKindFile || file.Status != sqlcgen.FileStatusActive || !file.Size.Valid || file.Size.Int64 < 0 {
		writeJSONMessage(w, http.StatusNotFound, "stream_not_found", "This external playback link is closed or unavailable.")
		return
	}
	total := file.Size.Int64
	rangeValue := r.Header.Get("Range")
	byteRange, partial, err := parseExternalRange(rangeValue, total)
	if err != nil {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", total))
		writeJSONMessage(w, http.StatusRequestedRangeNotSatisfiable, "range_not_satisfiable", "The requested byte range is not satisfiable.")
		return
	}
	contentType := "application/octet-stream"
	if file.MimeType.Valid && strings.TrimSpace(file.MimeType.String) != "" {
		contentType = file.MimeType.String
	}
	status := http.StatusOK
	if partial {
		status = http.StatusPartialContent
	}
	var (
		download  *transfer.Download
		streamCtx = r.Context()
	)
	if r.Method == http.MethodGet {
		var cancel context.CancelFunc
		streamCtx, cancel = context.WithCancel(r.Context())
		defer cancel()
		streamID := h.registerStream(grant.FileID, cancel)
		defer h.unregisterStream(streamID)
		go h.watchGrant(streamCtx, grant.FileID, cancel)
		download, err = h.downloader.Open(streamCtx, transfer.DownloadRequest{
			UserID: grant.UserID, FileID: fileID, Offset: byteRange.Offset, Length: byteRange.Length,
		})
		if err != nil {
			h.logger.Warn("external_playback.open_failed", "error", err, "file_id", grant.FileID)
			writeJSONMessage(w, http.StatusNotFound, "stream_not_found", "This external playback link is closed or unavailable.")
			return
		}
		defer download.Reader.Close()
	}
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Disposition", externalContentDisposition(file.Name))
	w.Header().Set("Content-Length", strconv.FormatInt(byteRange.Length, 10))
	w.Header().Set("Content-Type", contentType)
	if file.ModTime.Valid {
		w.Header().Set("Last-Modified", file.ModTime.Time.UTC().Format(http.TimeFormat))
	}
	if file.HashValue.Valid && file.HashValue.String != "" {
		w.Header().Set("ETag", file.HashValue.String)
	}
	if partial {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", byteRange.Offset, byteRange.Offset+byteRange.Length-1, total))
	}
	w.WriteHeader(status)
	if download == nil {
		return
	}
	if _, err := io.CopyN(w, download.Reader, byteRange.Length); err != nil &&
		!isExpectedExternalEnd(streamCtx, err) {
		h.logger.Warn("external_playback.stream_failed", "error", err, "file_id", grant.FileID)
	}
}

func isExpectedExternalEnd(ctx context.Context, err error) bool {
	return ctx.Err() != nil || errors.Is(err, context.Canceled) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE)
}

type externalByteRange struct{ Offset, Length int64 }

func parseExternalRange(value string, total int64) (externalByteRange, bool, error) {
	if total < 0 {
		return externalByteRange{}, false, transfer.ErrRangeNotSatisfiable
	}
	if strings.TrimSpace(value) == "" {
		return externalByteRange{Offset: 0, Length: total}, false, nil
	}
	if !strings.HasPrefix(value, "bytes=") || strings.Contains(value, ",") {
		return externalByteRange{}, true, transfer.ErrRangeNotSatisfiable
	}
	parts := strings.SplitN(strings.TrimPrefix(value, "bytes="), "-", 2)
	if len(parts) != 2 {
		return externalByteRange{}, true, transfer.ErrRangeNotSatisfiable
	}
	if parts[0] == "" {
		suffix, err := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
		if err != nil || suffix <= 0 || total == 0 {
			return externalByteRange{}, true, transfer.ErrRangeNotSatisfiable
		}
		if suffix > total {
			suffix = total
		}
		return externalByteRange{Offset: total - suffix, Length: suffix}, true, nil
	}
	start, err := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
	if err != nil || start < 0 || start >= total {
		return externalByteRange{}, true, transfer.ErrRangeNotSatisfiable
	}
	if strings.TrimSpace(parts[1]) == "" {
		return externalByteRange{Offset: start, Length: total - start}, true, nil
	}
	end, err := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
	if err != nil || end < start {
		return externalByteRange{}, true, transfer.ErrRangeNotSatisfiable
	}
	if end >= total {
		end = total - 1
	}
	return externalByteRange{Offset: start, Length: end - start + 1}, true, nil
}

func externalContentDisposition(name string) string {
	value := mime.FormatMediaType("inline", map[string]string{"filename": name})
	if value == "" {
		return "inline"
	}
	return value
}
