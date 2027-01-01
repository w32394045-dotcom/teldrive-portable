package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/tgdrive/teldrive/v2/internal/desktop"
	"github.com/tgdrive/teldrive/v2/internal/jobs"
)

const (
	minPickedChunkSize     = int64(64 << 20)
	maxPickedChunkSize     = int64(2000 << 20)
	defaultPickedChunkSize = int64(512 << 20)
	defaultRandomMinChunk  = int64(512 << 20)
	defaultRandomMaxChunk  = int64(1024 << 20)
)

type pickedUploadSource struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Size int64  `json:"size,omitempty"`
}

type pickedUploadResponse struct {
	JobID   string               `json:"jobId"`
	BatchID string               `json:"batchId"`
	Sources []pickedUploadSource `json:"sources"`
}

// serveUploadPick is the local, zero-copy upload path. The browser asks this
// server to show Windows' own picker; the paths come back from the dialog and
// never travel through the page. The service records only those paths in a
// durable upload job.
func (h *desktopHandler) serveUploadPick(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.authorize(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSONMessage(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use POST.")
		return
	}
	// Browsing this computer's disk is only offered to the person sitting at
	// this computer, over loopback, through the signed-in browser session.
	if !isLocalMachineRequest(r) {
		writeJSONMessage(w, http.StatusForbidden, "local_only",
			"Opening the native file picker is only available on this computer.")
		return
	}
	if h.shell == nil || h.jobs == nil || h.catalog == nil {
		writeJSONMessage(w, http.StatusNotImplemented, "unsupported",
			"Native upload picker is not available in this server.")
		return
	}
	var body struct {
		Kind            string `json:"kind"`
		Destination     string `json:"destination"`
		ParentID        string `json:"parentId"`
		Encryption      bool   `json:"encryption"`
		ConflictPolicy  string `json:"conflictPolicy"`
		PartSize        int64  `json:"partSize"`
		PartConcurrency int    `json:"partConcurrency"`
		RandomPartSize  bool   `json:"randomPartSize"`
		MinPartSize     int64  `json:"minPartSize"`
		MaxPartSize     int64  `json:"maxPartSize"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body); err != nil {
		writeJSONMessage(w, http.StatusBadRequest, "invalid_request", "The upload request could not be read.")
		return
	}
	if body.Kind != "files" && body.Kind != "folder" {
		writeJSONMessage(w, http.StatusUnprocessableEntity, "invalid_upload_selection", "kind must be files or folder.")
		return
	}
	destination := strings.TrimSpace(body.Destination)
	parentID := strings.TrimSpace(body.ParentID)
	if parentID != "" {
		if _, err := uuid.Parse(parentID); err != nil {
			writeJSONMessage(w, http.StatusUnprocessableEntity, "invalid_upload_selection", "parentId is not a folder id.")
			return
		}
	} else {
		if destination == "" {
			destination = "/"
		}
		if !strings.HasPrefix(destination, "/") {
			if _, err := uuid.Parse(destination); err != nil {
				writeJSONMessage(w, http.StatusUnprocessableEntity, "invalid_upload_selection", "destination must be a folder id or an absolute path.")
				return
			}
		}
	}
	conflictPolicy := strings.ToLower(strings.TrimSpace(body.ConflictPolicy))
	switch conflictPolicy {
	case "":
		conflictPolicy = "rename"
	case "fail", "replace", "rename":
	default:
		writeJSONMessage(w, http.StatusUnprocessableEntity, "invalid_upload_selection", "Unknown conflict policy.")
		return
	}
	chunkSize := body.PartSize
	if chunkSize == 0 {
		chunkSize = defaultPickedChunkSize
	}
	if chunkSize < minPickedChunkSize || chunkSize > maxPickedChunkSize {
		writeJSONMessage(w, http.StatusUnprocessableEntity, "invalid_upload_selection", "Part size must be between 64 MiB and 2000 MiB.")
		return
	}
	randomMin, randomMax := int64(0), int64(0)
	if body.RandomPartSize {
		var rangeErr error
		randomMin, randomMax, rangeErr = normalizePickedRandomChunkRange(body.MinPartSize, body.MaxPartSize)
		if rangeErr != nil {
			writeJSONMessage(w, http.StatusUnprocessableEntity, "invalid_upload_selection", rangeErr.Error())
			return
		}
	}
	concurrency := body.PartConcurrency
	if concurrency == 0 {
		concurrency = 4
	}
	if concurrency < 1 || concurrency > 16 {
		writeJSONMessage(w, http.StatusUnprocessableEntity, "invalid_upload_selection", "Part concurrency must be between 1 and 16.")
		return
	}
	if !h.pickerMu.TryLock() {
		writeJSONMessage(w, http.StatusConflict, "picker_busy", "A file picker is already open.")
		return
	}
	defer h.pickerMu.Unlock()

	initial := filepath.Clean(h.store.Get().DownloadDir)
	if initial == "." || initial == "" {
		initial = desktop.DefaultDownloadDir()
	}
	var paths []string
	if body.Kind == "folder" {
		// SHBrowseForFolderW treats a root PIDL as a boundary, so pass no
		// initial folder here: the person must be able to reach every drive.
		picked, pickedOK := h.shell.ChooseFolder("选择要上传的文件夹", "")
		if !pickedOK {
			writeJSONMessage(w, http.StatusConflict, "cancelled", "No folder was selected.")
			return
		}
		paths = []string{picked}
	} else {
		picked, err := h.shell.ChooseFiles("选择要上传的文件", initial)
		if err != nil {
			switch {
			case errors.Is(err, desktop.ErrPickerCancelled):
				writeJSONMessage(w, http.StatusConflict, "cancelled", "No files were selected.")
			case errors.Is(err, desktop.ErrPickerUnavailable):
				writeJSONMessage(w, http.StatusNotImplemented, "unsupported", "Native file picker is unavailable.")
			default:
				h.logger.Error("desktop.upload_pick_failed", "error", err)
				writeJSONMessage(w, http.StatusInternalServerError, "picker_failed", "The file picker could not be opened.")
			}
			return
		}
		paths = picked
	}
	cleanPaths, summaries, err := preparePickedPaths(paths)
	if err != nil {
		writeJSONMessage(w, http.StatusUnprocessableEntity, "invalid_upload_selection", err.Error())
		return
	}
	if len(cleanPaths) == 0 {
		writeJSONMessage(w, http.StatusUnprocessableEntity, "invalid_upload_selection", "Nothing uploadable was selected.")
		return
	}
	sources := make([]jobs.UploadSource, 0, len(cleanPaths))
	for _, path := range cleanPaths {
		sources = append(sources, jobs.UploadSource{
			Type: "picked_local", Path: path, DestinationPath: filepath.Base(path),
		})
	}
	// Prefer the resolved folder id when the page has one. The worker accepts a
	// root-relative path too, which covers the drive root and older pages.
	jobDestination := destination
	if parentID != "" {
		jobDestination = parentID
	}
	batchID := uuid.NewString()
	job, err := h.jobs.InsertUploadBatch(r.Context(), jobs.UploadBatchArgs{
		BatchID: batchID, UserID: userID, Destination: jobDestination, Sources: sources,
		PartConcurrency: concurrency, ChunkSize: chunkSize, Encryption: body.Encryption,
		ConflictPolicy: conflictPolicy, RandomPartSize: body.RandomPartSize,
		MinPartSize: randomMin, MaxPartSize: randomMax,
	})
	if err != nil {
		h.logger.Error("desktop.upload_enqueue_failed", "error", err)
		writeJSONMessage(w, http.StatusInternalServerError, "upload_enqueue_failed", "The upload could not be queued.")
		return
	}
	writeJSON(w, http.StatusCreated, pickedUploadResponse{
		JobID: strconv.FormatInt(job.ID, 10), BatchID: batchID, Sources: summaries,
	})
}

func normalizePickedRandomChunkRange(minSize, maxSize int64) (int64, int64, error) {
	if minSize == 0 {
		minSize = defaultRandomMinChunk
	}
	if maxSize == 0 {
		maxSize = defaultRandomMaxChunk
	}
	if minSize < minPickedChunkSize || minSize > maxPickedChunkSize ||
		maxSize < minPickedChunkSize || maxSize > maxPickedChunkSize {
		return 0, 0, errors.New("Random part size range must be between 64 MiB and 2000 MiB.")
	}
	if minSize > maxSize {
		return 0, 0, errors.New("Minimum part size must not exceed maximum part size.")
	}
	return minSize, maxSize, nil
}

func preparePickedPaths(paths []string) ([]string, []pickedUploadSource, error) {
	seen := make(map[string]struct{}, len(paths))
	clean := make([]string, 0, len(paths))
	summaries := make([]pickedUploadSource, 0, len(paths))
	for _, raw := range paths {
		path := filepath.Clean(strings.TrimSpace(raw))
		if path == "" || !filepath.IsAbs(path) {
			return nil, nil, fmt.Errorf("the picker returned a path that is not absolute")
		}
		key := strings.ToLower(path)
		if _, exists := seen[key]; exists {
			continue
		}
		info, err := os.Lstat(path)
		if err != nil {
			return nil, nil, fmt.Errorf("selected path is no longer available: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, nil, fmt.Errorf("symlink selections are not supported")
		}
		source := pickedUploadSource{Name: filepath.Base(path), Kind: "file", Size: info.Size()}
		if info.IsDir() {
			if filepath.Dir(path) == path {
				return nil, nil, fmt.Errorf("select a folder, not an entire drive")
			}
			source.Kind, source.Size = "folder", 0
		} else if !info.Mode().IsRegular() {
			return nil, nil, fmt.Errorf("selection is not a regular file or folder")
		}
		seen[key] = struct{}{}
		clean = append(clean, path)
		summaries = append(summaries, source)
	}
	return clean, summaries, nil
}

func isLocalMachineRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	remoteHost, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remoteHost = r.RemoteAddr
	}
	remoteIP := net.ParseIP(strings.Trim(strings.TrimSpace(remoteHost), "[]"))
	if remoteIP == nil || !remoteIP.IsLoopback() {
		return false
	}
	// A request proxied from the LAN can arrive over loopback, but it still
	// carries the non-loopback Host the remote browser used. Requiring both
	// keeps the native picker on the physical machine.
	host := strings.TrimSpace(r.Host)
	if parsedHost, _, splitErr := net.SplitHostPort(host); splitErr == nil {
		host = parsedHost
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	hostIP := net.ParseIP(host)
	return hostIP != nil && hostIP.IsLoopback()
}
