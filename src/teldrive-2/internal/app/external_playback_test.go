package app

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/tgdrive/teldrive/v2/internal/db/sqlcgen"
	"github.com/tgdrive/teldrive/v2/internal/streamlinks"
	"github.com/tgdrive/teldrive/v2/internal/transfer"
)

func TestParseExternalRange(t *testing.T) {
	tests := []struct {
		value   string
		total   int64
		offset  int64
		length  int64
		partial bool
		ok      bool
	}{
		{"", 10, 0, 10, false, true},
		{"bytes=2-5", 10, 2, 4, true, true},
		{"bytes=7-", 10, 7, 3, true, true},
		{"bytes=-3", 10, 7, 3, true, true},
		{"bytes=2-99", 10, 2, 8, true, true},
		{"bytes=10-", 10, 0, 0, true, false},
		{"bytes=0-1,4-5", 10, 0, 0, true, false},
		{"items=0-1", 10, 0, 0, true, false},
	}
	for _, test := range tests {
		got, partial, err := parseExternalRange(test.value, test.total)
		if (err == nil) != test.ok {
			t.Errorf("parseExternalRange(%q) error = %v, ok=%v", test.value, err, test.ok)
			continue
		}
		if !test.ok {
			continue
		}
		if partial != test.partial || got.Offset != test.offset || got.Length != test.length {
			t.Errorf("parseExternalRange(%q) = %+v partial=%v", test.value, got, partial)
		}
	}
}

func TestExternalStreamServesRangeAndStopsAfterRevoke(t *testing.T) {
	fileID := uuid.New()
	content := []byte("0123456789abcdef")
	file := &sqlcgen.File{
		ID: pgtype.UUID{Bytes: fileID, Valid: true}, UserID: 7, Name: "电影.mkv",
		Kind: sqlcgen.FileKindFile, Status: sqlcgen.FileStatusActive,
		Size:     pgtype.Int8{Int64: int64(len(content)), Valid: true},
		MimeType: pgtype.Text{String: "video/x-matroska", Valid: true},
	}
	now := time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC)
	store := streamlinks.NewStore(filepath.Join(t.TempDir(), "external-playback.json"))
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	grant, err := store.Open(fileID.String(), 7, 600, streamlinks.ProtocolHTTP, now)
	if err != nil {
		t.Fatal(err)
	}
	handler := &externalPlaybackHandler{
		links: store, catalog: externalTestCatalog{file: file},
		downloader: externalTestDownloader{file: file, content: content},
		now:        func() time.Time { return now }, active: map[uint64]externalActiveStream{},
	}

	request := httptest.NewRequest(http.MethodGet, "/s/"+grant.Code+"/movie.mkv", nil)
	request.Header.Set("Range", "bytes=2-6")
	recorder := httptest.NewRecorder()
	handler.ServeStream(recorder, request)
	if recorder.Code != http.StatusPartialContent {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Body.String(); got != "23456" {
		t.Fatalf("body = %q, want 23456", got)
	}
	if got := recorder.Header().Get("Content-Range"); got != "bytes 2-6/16" {
		t.Fatalf("Content-Range = %q", got)
	}
	if got := recorder.Header().Get("Accept-Ranges"); got != "bytes" {
		t.Fatalf("Accept-Ranges = %q", got)
	}
	if got := recorder.Header().Get("Content-Type"); got != "video/x-matroska" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}

	head := httptest.NewRequest(http.MethodHead, "/s/"+grant.Code, nil)
	headRecorder := httptest.NewRecorder()
	handler.ServeStream(headRecorder, head)
	if headRecorder.Code != http.StatusOK || headRecorder.Body.Len() != 0 {
		t.Fatalf("HEAD status=%d bodylen=%d", headRecorder.Code, headRecorder.Body.Len())
	}
	if got := headRecorder.Header().Get("Content-Length"); got != "16" {
		t.Fatalf("HEAD Content-Length = %q", got)
	}

	if _, err := store.Revoke(fileID.String()); err != nil {
		t.Fatal(err)
	}
	closed := httptest.NewRecorder()
	handler.ServeStream(closed, httptest.NewRequest(http.MethodGet, "/s/"+grant.Code, nil))
	if closed.Code != http.StatusNotFound {
		t.Fatalf("revoked stream status = %d", closed.Code)
	}
}

func TestExternalStreamRequiresAnActiveUnexpiredChannel(t *testing.T) {
	fileID := uuid.New()
	content := []byte("video")
	file := &sqlcgen.File{
		ID: pgtype.UUID{Bytes: fileID, Valid: true}, UserID: 7, Name: "movie.mp4",
		Kind: sqlcgen.FileKindFile, Status: sqlcgen.FileStatusActive,
		Size: pgtype.Int8{Int64: int64(len(content)), Valid: true},
	}
	now := time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC)
	store := streamlinks.NewStore(filepath.Join(t.TempDir(), "external-playback.json"))
	grant, err := store.Open(fileID.String(), 7, 60, streamlinks.ProtocolHTTP, now)
	if err != nil {
		t.Fatal(err)
	}
	handler := &externalPlaybackHandler{
		links: store, catalog: externalTestCatalog{file: file},
		downloader: externalTestDownloader{file: file, content: content},
		now:        func() time.Time { return now }, active: map[uint64]externalActiveStream{},
	}
	before := httptest.NewRecorder()
	handler.ServeStream(before, httptest.NewRequest(http.MethodGet, "/s/"+grant.Code, nil))
	if before.Code != http.StatusOK || before.Body.String() != "video" {
		t.Fatalf("active stream = %d %q", before.Code, before.Body.String())
	}
	badRange := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/s/"+grant.Code, nil)
	request.Header.Set("Range", "bytes=99-")
	handler.ServeStream(badRange, request)
	if badRange.Code != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("bad range status = %d", badRange.Code)
	}
	handler.now = func() time.Time { return now.Add(61 * time.Second) }
	expired := httptest.NewRecorder()
	handler.ServeStream(expired, httptest.NewRequest(http.MethodGet, "/s/"+grant.Code, nil))
	if expired.Code != http.StatusNotFound {
		t.Fatalf("expired stream status = %d", expired.Code)
	}
	invalid := httptest.NewRecorder()
	handler.ServeStream(invalid, httptest.NewRequest(http.MethodGet, "/s/never-issued", nil))
	if invalid.Code != http.StatusNotFound {
		t.Fatalf("unknown code status = %d", invalid.Code)
	}
}

func TestExternalStreamCancelStopsActiveReader(t *testing.T) {
	fileID := uuid.New()
	content := bytes.Repeat([]byte("a"), 1<<20)
	file := &sqlcgen.File{
		ID: pgtype.UUID{Bytes: fileID, Valid: true}, UserID: 7, Name: "big.mp4",
		Kind: sqlcgen.FileKindFile, Status: sqlcgen.FileStatusActive,
		Size: pgtype.Int8{Int64: int64(len(content)), Valid: true},
	}
	now := time.Now().UTC()
	store := streamlinks.NewStore(filepath.Join(t.TempDir(), "external-playback.json"))
	grant, err := store.Open(fileID.String(), 7, 600, streamlinks.ProtocolHTTP, now)
	if err != nil {
		t.Fatal(err)
	}
	handler := &externalPlaybackHandler{
		links: store, catalog: externalTestCatalog{file: file},
		downloader: externalTestDownloader{file: file, content: content, block: true},
		now:        func() time.Time { return now }, active: map[uint64]externalActiveStream{},
	}
	// Register through the same API used by a live request, then close the
	// channel just as the management endpoint does.
	ctx, cancel := context.WithCancel(context.Background())
	id := handler.registerStream(fileID.String(), cancel)
	done := make(chan struct{})
	go func() {
		_, _ = handler.downloader.Open(ctx, transfer.DownloadRequest{UserID: 7, FileID: fileID, Offset: 0, Length: int64(len(content))})
		close(done)
	}()
	handler.cancelFileStreams(fileID.String())
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("closing the channel did not cancel the active stream")
	}
	handler.unregisterStream(id)
	if len(handler.active) != 0 {
		t.Fatalf("active streams left = %d", len(handler.active))
	}
	_ = grant
}

type externalTestCatalog struct{ file *sqlcgen.File }

func (c externalTestCatalog) Get(context.Context, int64, uuid.UUID) (*sqlcgen.File, error) {
	return c.file, nil
}

func (c externalTestCatalog) Parts(context.Context, int64, uuid.UUID) ([]*sqlcgen.FilePart, error) {
	return []*sqlcgen.FilePart{{
		PartNo: 1, ChannelID: 1, MessageID: 1,
		PlainSize:  pgtype.Int8{Int64: c.file.Size.Int64, Valid: true},
		StoredSize: pgtype.Int8{Int64: c.file.Size.Int64, Valid: true},
	}}, nil
}

type externalTestDownloader struct {
	file    *sqlcgen.File
	content []byte
	block   bool
}

func (d externalTestDownloader) Open(ctx context.Context, request transfer.DownloadRequest) (*transfer.Download, error) {
	if d.block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	length := request.Length
	if length < 0 {
		length = int64(len(d.content)) - request.Offset
	}
	reader := &externalTestReader{Reader: bytes.NewReader(d.content[request.Offset : request.Offset+length]), ctx: ctx}
	return &transfer.Download{
		Reader: reader, File: d.file, Offset: request.Offset, Length: length,
		TotalSize: int64(len(d.content)), ContentType: "video/mp4",
	}, nil
}

type externalTestReader struct {
	*bytes.Reader
	ctx context.Context
}

func (r *externalTestReader) Read(p []byte) (int, error) {
	select {
	case <-r.ctx.Done():
		return 0, r.ctx.Err()
	default:
		return r.Reader.Read(p)
	}
}

func (r *externalTestReader) Close() error { return nil }

var _ io.ReadCloser = (*externalTestReader)(nil)
