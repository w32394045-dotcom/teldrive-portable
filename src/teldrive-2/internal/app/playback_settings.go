package app

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/tgdrive/teldrive/v2/internal/authn"
	"github.com/tgdrive/teldrive/v2/internal/lanaccess"
	"github.com/tgdrive/teldrive/v2/internal/streambuffer"
)

const playbackSettingsPath = "/api/playback/settings"

type playbackSettingsConfig struct {
	authService *authn.Service
	devices     *lanaccess.Store
	settings    *streambuffer.Store
	logger      *slog.Logger
}

type playbackSettingsHandler struct {
	auth     *authn.Service
	devices  *lanaccess.Store
	settings *streambuffer.Store
	logger   *slog.Logger
}

type playbackSettingsResponse struct {
	BufferBytes    int64 `json:"bufferBytes"`
	MinBufferBytes int64 `json:"minBufferBytes"`
	MaxBufferBytes int64 `json:"maxBufferBytes"`
	ChunkBytes     int64 `json:"chunkBytes"`
}

func newPlaybackSettingsHandler(config playbackSettingsConfig) (*playbackSettingsHandler, error) {
	if config.settings == nil {
		return nil, errors.New("the playback settings handler requires a buffer store")
	}
	if config.logger == nil {
		config.logger = slog.Default()
	}
	return &playbackSettingsHandler{
		auth: config.authService, devices: config.devices, settings: config.settings, logger: config.logger,
	}, nil
}

func (h *playbackSettingsHandler) response() playbackSettingsResponse {
	return playbackSettingsResponse{
		BufferBytes:    h.settings.Settings().BufferBytes,
		MinBufferBytes: streambuffer.MinBytes,
		MaxBufferBytes: streambuffer.MaxBytes,
		ChunkBytes:     streambuffer.ChunkBytes,
	}
}

func (h *playbackSettingsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != playbackSettingsPath {
		writeJSONMessage(w, http.StatusNotFound, "not_found", "Unknown playback settings endpoint.")
		return
	}
	if _, ok := authorizeManager(w, r, h.auth,
		"Only an instance owner or administrator can change playback settings.", h.devices); !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, h.response())
	case http.MethodPut:
		var body struct {
			BufferBytes int64 `json:"bufferBytes"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&body); err != nil {
			writeJSONMessage(w, http.StatusBadRequest, "invalid_request", "The playback settings could not be read.")
			return
		}
		if err := h.settings.SetBufferBytes(body.BufferBytes); err != nil {
			if errors.Is(err, streambuffer.ErrInvalidBytes) {
				writeJSONMessage(w, http.StatusUnprocessableEntity, "invalid_buffer_size",
					"Buffer size must be between 1 MiB and 4 GiB.")
				return
			}
			h.logger.Error("playback.settings_save_failed", "error", err)
			writeJSONMessage(w, http.StatusInternalServerError, "save_failed", "The playback settings could not be saved.")
			return
		}
		writeJSON(w, http.StatusOK, h.response())
	default:
		w.Header().Set("Allow", "GET, PUT")
		writeJSONMessage(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET or PUT.")
	}
}
