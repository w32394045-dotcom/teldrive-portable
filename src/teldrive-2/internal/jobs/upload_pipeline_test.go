package jobs

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/tgdrive/teldrive/v2/internal/catalog"
	"github.com/tgdrive/teldrive/v2/internal/channels"
	"github.com/tgdrive/teldrive/v2/internal/database"
	"github.com/tgdrive/teldrive/v2/internal/db/sqlcgen"
	"github.com/tgdrive/teldrive/v2/internal/dbtypes"
	"github.com/tgdrive/teldrive/v2/internal/telegramstore"
	"github.com/tgdrive/teldrive/v2/internal/transfer"
	"github.com/tgdrive/teldrive/v2/internal/uploads"
)

type memoryUploadStorage struct {
	mu     sync.Mutex
	nextID int64
	parts  map[int64][]byte
}

func (s *memoryUploadStorage) Upload(_ context.Context, request telegramstore.UploadRequest) (telegramstore.StoredPart, error) {
	body, err := io.ReadAll(request.Reader)
	if err != nil {
		return telegramstore.StoredPart{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	if s.parts == nil {
		s.parts = map[int64][]byte{}
	}
	id := s.nextID
	s.parts[id] = body
	return telegramstore.StoredPart{ChannelID: request.ChannelID, MessageID: id, Size: int64(len(body))}, nil
}

func (s *memoryUploadStorage) OpenRange(context.Context, telegramstore.RangeRequest) (io.ReadCloser, error) {
	return nil, errors.New("not implemented")
}

func (s *memoryUploadStorage) DeleteMessages(context.Context, int64, int64, []int64) error {
	return nil
}

func (s *memoryUploadStorage) CopyPart(context.Context, int64, int64, int64, int64) (telegramstore.StoredPart, error) {
	return telegramstore.StoredPart{}, errors.New("not implemented")
}

func (s *memoryUploadStorage) CreateChannel(context.Context, int64, string) (telegramstore.Channel, error) {
	return telegramstore.Channel{}, errors.New("not implemented")
}

func (s *memoryUploadStorage) DeleteChannel(context.Context, int64, int64) error { return nil }

func (s *memoryUploadStorage) content() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var all []byte
	for id := int64(1); id <= s.nextID; id++ {
		all = append(all, s.parts[id]...)
	}
	return string(all)
}

// TestUploadSourceWorkerPickedLocalWritesCatalogAndStoresBytes exercises the
// zero-copy backend path end to end on a real SQLite database, catalog and
// multipart pipeline, with only Telegram's object storage replaced in memory.
func TestUploadSourceWorkerPickedLocalWritesCatalogAndStoresBytes(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	pool, err := database.Open(ctx, database.Config{Path: filepath.Join(dir, "teldrive.db")})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	if err := database.Migrate(ctx, pool, filepath.Join(dir, "backups"), nil); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	queries := sqlcgen.New(pool)
	if _, err := queries.UpsertUser(ctx, sqlcgen.UpsertUserParams{UserID: 1, DisplayName: dbtypes.Text("owner"), Premium: false}); err != nil {
		t.Fatalf("create user: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO channels (channel_id, user_id, name, selected) VALUES (9, 1, 'test', 1)`); err != nil {
		t.Fatalf("create selected channel: %v", err)
	}

	// A folder selected in the native picker: its own name is preserved and the
	// nested structure is recreated in the drive.
	sourceRoot := filepath.Join(dir, "source")
	folder := filepath.Join(sourceRoot, "我的 文件夹")
	if err := os.MkdirAll(filepath.Join(folder, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	payload := "direct-from-disk-payload"
	filePath := filepath.Join(folder, "nested", "报告.txt")
	if err := os.WriteFile(filePath, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	filter, err := newUploadFilter(nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	expanded, err := expandLocalSource(UploadSource{Type: "picked_local", Path: folder, DestinationPath: "我的 文件夹"}, filter)
	if err != nil || len(expanded) != 1 {
		t.Fatalf("expand picked folder = %#v, %v", expanded, err)
	}

	catalogService := catalog.NewService(pool, nil)
	uploadService := uploads.NewService(pool, time.Hour)
	uploadService.SetCacheInvalidator(catalogService)
	channelService := channels.NewService(pool, nil, channels.Config{})
	storage := &memoryUploadStorage{}
	pipeline := transfer.NewPipeline(uploadService, channelService, storage, nil, transfer.Config{UploadThreads: 1})
	worker := NewUploadSourceWorker(pool, catalogService, uploadService, pipeline, nil, 0)

	args := UploadSourceArgs{
		BatchID: uuid.NewString(), SourceIndex: 0, UserID: 1,
		Source: expanded[0], PartConcurrency: 1, ChunkSize: 64 << 20,
		ConflictPolicy: "rename",
	}
	if err := worker.Work(ctx, &Task[UploadSourceArgs]{Args: args}); err != nil {
		t.Fatalf("backend upload failed: %v", err)
	}
	if got := storage.content(); got != payload {
		t.Fatalf("stored bytes = %q, want %q", got, payload)
	}
	var name, kind string
	var size int64
	if err := pool.QueryRow(ctx, `SELECT name, kind, size FROM files WHERE user_id = 1 AND kind = 'file'`).Scan(&name, &kind, &size); err != nil {
		t.Fatalf("read uploaded catalog row: %v", err)
	}
	if name != "报告.txt" || kind != "file" || size != int64(len(payload)) {
		t.Fatalf("catalog row = %q %q %d", name, kind, size)
	}
	var folderCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM files WHERE user_id = 1 AND kind = 'folder' AND name IN ('我的 文件夹', 'nested')`).Scan(&folderCount); err != nil || folderCount != 2 {
		t.Fatalf("recreated folders = %d, err=%v; want 2", folderCount, err)
	}

	// The upload settings' conflict policy is honoured by the backend path too.
	rename := args
	rename.BatchID = uuid.NewString()
	rename.ConflictPolicy = "rename"
	if err := worker.Work(ctx, &Task[UploadSourceArgs]{Args: rename}); err != nil {
		t.Fatalf("second upload with rename policy failed: %v", err)
	}
	var renamed string
	if err := pool.QueryRow(ctx, `SELECT name FROM files WHERE user_id = 1 AND kind = 'file' AND name = '报告 (1).txt'`).Scan(&renamed); err != nil {
		t.Fatalf("renamed upload not found: %v", err)
	}
	fail := args
	fail.BatchID = uuid.NewString()
	fail.ConflictPolicy = "fail"
	if err := worker.Work(ctx, &Task[UploadSourceArgs]{Args: fail}); err == nil {
		t.Fatal("fail conflict policy must reject an existing name")
	}
}
