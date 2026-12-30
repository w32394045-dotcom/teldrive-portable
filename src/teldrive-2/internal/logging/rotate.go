package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// RotatingFile is an io.Writer that appends to a log file and rotates it when
// it would grow past MaxBytes, keeping at most MaxFiles archives. The old
// PostgreSQL launcher had no rotation at all: postgres.log reached 18 MB before
// anyone noticed. Logs now live under <data-dir>/logs with a bounded footprint.
type RotatingFile struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	maxFiles int
	file     *os.File
	size     int64
}

// NewRotatingFile opens (creating if needed) path for appending. maxBytes <= 0
// defaults to 10 MiB; maxFiles <= 0 defaults to 5.
func NewRotatingFile(path string, maxBytes int64, maxFiles int) (*RotatingFile, error) {
	if maxBytes <= 0 {
		maxBytes = 10 << 20
	}
	if maxFiles <= 0 {
		maxFiles = 5
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create log directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open log file: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	return &RotatingFile{path: path, maxBytes: maxBytes, maxFiles: maxFiles, file: file, size: info.Size()}, nil
}

// Path returns the active log file path.
func (r *RotatingFile) Path() string { return r.path }

func (r *RotatingFile) archiveName(index int) string {
	ext := filepath.Ext(r.path)
	base := strings.TrimSuffix(r.path, ext)
	return fmt.Sprintf("%s.%d%s", base, index, ext)
}

func (r *RotatingFile) rotate() error {
	if err := r.file.Close(); err != nil {
		return err
	}
	// Drop the oldest archive, then shift every other archive up by one.
	_ = os.Remove(r.archiveName(r.maxFiles))
	for i := r.maxFiles - 1; i >= 1; i-- {
		if err := os.Rename(r.archiveName(i), r.archiveName(i+1)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := os.Rename(r.path, r.archiveName(1)); err != nil && !os.IsNotExist(err) {
		return err
	}
	file, err := os.OpenFile(r.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	r.file = file
	r.size = 0
	return nil
}

// Write implements io.Writer with size-based rotation.
func (r *RotatingFile) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.file == nil {
		return 0, os.ErrClosed
	}
	if r.size+int64(len(p)) > r.maxBytes && r.size > 0 {
		if err := r.rotate(); err != nil {
			// Keep logging rather than losing the line; the file simply grows.
			fmt.Fprintf(os.Stderr, "teldrive: rotate log: %v\n", err)
		}
	}
	n, err := r.file.Write(p)
	r.size += int64(n)
	return n, err
}

// Close closes the active log file.
func (r *RotatingFile) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.file == nil {
		return nil
	}
	err := r.file.Close()
	r.file = nil
	return err
}
