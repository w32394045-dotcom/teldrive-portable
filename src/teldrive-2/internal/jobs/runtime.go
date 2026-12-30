package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/tgdrive/teldrive/v2/internal/bots"
	"github.com/tgdrive/teldrive/v2/internal/catalog"
	tddb "github.com/tgdrive/teldrive/v2/internal/database"
	"github.com/tgdrive/teldrive/v2/internal/telegramstore"
	"github.com/tgdrive/teldrive/v2/internal/transfer"
	"github.com/tgdrive/teldrive/v2/internal/uploads"
)

const (
	uploadCleanupPeriodicID           = "teldrive-upload-cleanup"
	eventCleanupPeriodicID            = "teldrive-user-event-cleanup"
	trashCleanupPeriodicID            = "teldrive-trash-cleanup"
	purgePeriodicID                   = "teldrive-pending-file-purge"
	orphanCleanupPeriodicID           = "teldrive-orphaned-telegram-part-cleanup"
	uploadCleanupDefaultCron          = "@every 12h"
	eventCleanupDefaultCron           = "0 0 * * *"
	eventCleanupDefaultRetention      = "48h"
	trashCleanupDefaultCron           = "@every 12h"
	pendingDeletionCleanupDefaultCron = "@every 12h"
	orphanCleanupDefaultCron          = "@every 336h"
	maintenanceTimezone               = "UTC"
	maintenanceWorkers                = 2
	cleanupPeriodicID                 = uploadCleanupPeriodicID // deprecated compatibility name
)

var ErrRuntimeNotConfigured = errors.New("job runtime is not configured")

// Runtime is the durable job runner. It replaces River/RiverPro: jobs live in
// the `jobs` table of the SQLite database, workers are plain goroutines per
// queue, and periodic schedules live in `periodic_jobs`.
type Runtime struct {
	pool   *tddb.Pool
	logger *slog.Logger
	schema string

	purgeEnabled         bool
	orphanCleanupEnabled bool
	botProvisionEnabled  bool
	uploadEnabled        bool
	backupEnabled        bool

	handlers map[string]*handler
	wake     chan struct{}
	wg       sync.WaitGroup

	mu      sync.Mutex
	started bool
	cancel  context.CancelFunc
	done    chan struct{}

	runningMu sync.Mutex
	running   map[int64]context.CancelFunc
}

func NewRuntime(pool *tddb.Pool, storage telegramstore.Storage, purgeServices ...PurgeService) (*Runtime, error) {
	return NewRuntimeWithSchema(pool, storage, "main", purgeServices...)
}

func NewRuntimeWithSchema(pool *tddb.Pool, storage telegramstore.Storage, schema string, purgeServices ...PurgeService) (*Runtime, error) {
	return newRuntimeWithSchema(pool, storage, schema, nil, nil, 7*24*time.Hour, nil, nil, purgeServices)
}

func NewRuntimeWithSchemaAndBotProvision(pool *tddb.Pool, storage telegramstore.Storage, schema string, botService *bots.Service, encryptor any, uploadSessionTTL time.Duration, purgeServices ...PurgeService) (*Runtime, error) {
	return newRuntimeWithSchema(pool, storage, schema, botService, encryptor, uploadSessionTTL, nil, nil, purgeServices)
}

type UploaderServices struct {
	Catalog          *catalog.Service
	Uploads          *uploads.Service
	Pipeline         *transfer.Pipeline
	HTTPClient       *http.Client
	ActiveKeyVersion int32
	LocalImportRoots []string
}

func NewRuntimeWithServices(pool *tddb.Pool, storage telegramstore.Storage, schema string, botService *bots.Service, encryptor any, uploadSessionTTL time.Duration, uploader UploaderServices, purgeServices ...PurgeService) (*Runtime, error) {
	return newRuntimeWithSchema(pool, storage, schema, botService, encryptor, uploadSessionTTL, &uploader, nil, purgeServices)
}

// NewRuntimeWithBackup is NewRuntimeWithServices plus the drive-index snapshot
// worker.
func NewRuntimeWithBackup(pool *tddb.Pool, storage telegramstore.Storage, schema string, botService *bots.Service, encryptor any, uploadSessionTTL time.Duration, uploader UploaderServices, backupRunner BackupRunner, purgeServices ...PurgeService) (*Runtime, error) {
	return newRuntimeWithSchema(pool, storage, schema, botService, encryptor, uploadSessionTTL, &uploader, backupRunner, purgeServices)
}

func newRuntimeWithSchema(pool *tddb.Pool, storage telegramstore.Storage, schema string, botService *bots.Service, encryptor any, uploadSessionTTL time.Duration, uploader *UploaderServices, backupRunner BackupRunner, purgeServices []PurgeService) (*Runtime, error) {
	if pool == nil || storage == nil {
		return nil, ErrRuntimeNotConfigured
	}
	r := &Runtime{
		pool:     pool,
		logger:   slog.Default(),
		schema:   schema,
		handlers: map[string]*handler{},
		wake:     make(chan struct{}, 1),
		running:  map[int64]context.CancelFunc{},
	}
	addHandler(r, UploadCleanupSweepKind, NewUploadCleanupWorker(pool, storage))
	addHandler(r, EventCleanupKind, NewEventCleanupWorker(pool))

	var purgeService PurgeService
	if len(purgeServices) > 0 {
		purgeService = purgeServices[0]
	}
	if purgeService != nil {
		addHandler(r, PurgeSweepKind, NewPendingFilePurgeWorker(pool, purgeService))
		addHandler(r, TrashCleanupSweepKind, NewTrashCleanupWorker(pool, purgeService))
		r.purgeEnabled = true
	}
	lister, orphanCleanupEnabled := storage.(telegramstore.DocumentMessageLister)
	if orphanCleanupEnabled {
		minimumAge := 7 * 24 * time.Hour
		if uploadSessionTTL > 0 {
			minimumAge = uploadSessionTTL
		}
		addHandler(r, OrphanCleanupKind, NewOrphanedTelegramPartsCleanupWorker(pool, storage, lister, minimumAge))
		r.orphanCleanupEnabled = true
	}
	inviter, hasInviter := storage.(telegramstore.BotInviter)
	if hasInviter && botService != nil {
		addHandler(r, BotProvisionKind, NewBotProvisionWorker(pool, botService, inviter))
		r.botProvisionEnabled = true
	}
	if uploader != nil && uploader.Catalog != nil && uploader.Uploads != nil && uploader.Pipeline != nil {
		if uploader.HTTPClient == nil {
			uploader.HTTPClient = NewUploadHTTPClient()
		}
		addHandler(r, UploadBatchKind, NewUploadBatchWorker(uploader.HTTPClient, uploader.Catalog, uploader.LocalImportRoots))
		addHandler(r, UploadSourceKind, NewUploadSourceWorker(pool, uploader.Catalog, uploader.Uploads, uploader.Pipeline, uploader.HTTPClient, uploader.ActiveKeyVersion))
		r.uploadEnabled = true
	}
	if backupRunner != nil {
		addHandler(r, BackupKind, NewBackupWorker(backupRunner))
		r.backupEnabled = true
	}
	return r, nil
}

// RegisterHandlers is kept so tests can replace a worker after construction;
// the built-in workers are already registered by the constructors above.

func (r *Runtime) Start(ctx context.Context) error {
	if r == nil || r.pool == nil {
		return ErrRuntimeNotConfigured
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.started {
		return nil
	}
	if err := r.recoverInterrupted(ctx); err != nil {
		return err
	}
	if err := r.seedPeriodicDefaults(ctx); err != nil {
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	queues := map[string]int{CleanupQueue: maintenanceWorkers}
	if r.uploadEnabled {
		queues[UploadQueue] = 2
	}
	queues["default"] = 1
	for queue, workers := range queues {
		for i := 0; i < workers; i++ {
			r.wg.Add(1)
			go r.workerLoop(runCtx, queue)
		}
	}
	r.wg.Add(1)
	go r.schedulerLoop(runCtx)
	r.cancel = cancel
	r.started = true
	r.done = make(chan struct{})
	go func(done chan struct{}) {
		r.wg.Wait()
		close(done)
	}(r.done)
	r.poke()
	return nil
}

// recoverInterrupted makes jobs left running by a crash or forced kill
// claimable again.
func (r *Runtime) recoverInterrupted(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `UPDATE jobs SET state = 'available', lease_expires_at = NULL, attempted_at = NULL WHERE state = 'running'`)
	if err != nil {
		return fmt.Errorf("recover interrupted jobs: %w", err)
	}
	return nil
}

func (r *Runtime) Stop(ctx context.Context) error {
	if r == nil || r.pool == nil {
		return ErrRuntimeNotConfigured
	}
	r.mu.Lock()
	if !r.started {
		r.mu.Unlock()
		return nil
	}
	cancel, done := r.cancel, r.done
	r.started = false
	r.cancel = nil
	r.mu.Unlock()
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Runtime) InsertUploadCleanup(ctx context.Context) error {
	if r == nil || r.pool == nil {
		return ErrRuntimeNotConfigured
	}
	_, err := r.enqueue(ctx, UploadCleanupSweepKind, UploadCleanupSweepArgs{}, UploadCleanupSweepArgs{}.InsertOpts(), "")
	return err
}

// InsertCleanup is kept for callers using the previous generic name.
func (r *Runtime) InsertCleanup(ctx context.Context) error { return r.InsertUploadCleanup(ctx) }

// SyncBackupPeriodicJob makes the backup schedule match the settings: it
// upserts the periodic job when backups are on with an owner recorded, and
// removes it otherwise.
func (r *Runtime) SyncBackupPeriodicJob(ctx context.Context, enabled bool, interval time.Duration, userID int64) error {
	if r == nil || r.pool == nil || !r.backupEnabled {
		return ErrRuntimeNotConfigured
	}
	if !enabled || userID <= 0 || interval <= 0 {
		_, err := r.pool.Exec(ctx, `DELETE FROM periodic_jobs WHERE id = ?`, BackupPeriodicID)
		return err
	}
	args, err := json.Marshal(BackupArgs{UserID: userID})
	if err != nil {
		return fmt.Errorf("marshal backup periodic args: %w", err)
	}
	cron := "@every " + interval.String()
	next, err := nextRunTime(cron, maintenanceTimezone, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("compute backup schedule: %w", err)
	}
	if _, err := r.pool.Exec(ctx, `DELETE FROM periodic_jobs WHERE id = ?`, BackupPeriodicID); err != nil {
		return fmt.Errorf("replace backup periodic job: %w", err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO periodic_jobs (id, kind, args, queue, priority, max_attempts, tags, cron_expression, cron_timezone, next_run_at)
		VALUES (?, ?, ?, ?, 3, 3, '[]', ?, ?, ?)`, BackupPeriodicID, BackupKind, string(args), CleanupQueue, cron, maintenanceTimezone, next); err != nil {
		return fmt.Errorf("upsert backup periodic job: %w", err)
	}
	return nil
}

// InsertBackup queues a snapshot now (the settings page's "back up now").
func (r *Runtime) InsertBackup(ctx context.Context, userID int64) (Job, error) {
	if r == nil || r.pool == nil || !r.backupEnabled || userID <= 0 {
		return Job{}, ErrRuntimeNotConfigured
	}
	rec, err := r.enqueue(ctx, BackupKind, BackupArgs{UserID: userID}, BackupArgs{UserID: userID}.InsertOpts(), "")
	if err != nil {
		return Job{}, fmt.Errorf("insert backup job: %w", err)
	}
	return jobFromRecord(rec), nil
}

func (r *Runtime) InsertPurge(ctx context.Context) error {
	if r == nil || r.pool == nil || !r.purgeEnabled {
		return ErrRuntimeNotConfigured
	}
	_, err := r.enqueue(ctx, PurgeSweepKind, PurgeSweepArgs{}, PurgeSweepArgs{}.InsertOpts(), "")
	return err
}

func (r *Runtime) InsertBotProvision(ctx context.Context, userID int64, botIDs []int64) (string, error) {
	if r == nil || r.pool == nil || !r.botProvisionEnabled || userID <= 0 {
		return "", ErrRuntimeNotConfigured
	}
	botIDs = normalizedBotIDs(botIDs)
	if len(botIDs) == 0 {
		return "", nil
	}
	args := BotProvisionArgs{UserID: userID, BotIDs: botIDs}
	rec, err := r.enqueue(ctx, BotProvisionKind, args, args.InsertOpts(), "")
	if err != nil {
		return "", fmt.Errorf("insert bot provisioning job: %w", err)
	}
	return fmt.Sprintf("%d", rec.ID), nil
}

func (r *Runtime) InsertUploadBatch(ctx context.Context, args UploadBatchArgs) (Job, error) {
	if r == nil || r.pool == nil || !r.uploadEnabled || args.UserID <= 0 || len(args.Sources) == 0 {
		return Job{}, ErrRuntimeNotConfigured
	}
	if strings.TrimSpace(args.BatchID) == "" {
		args.BatchID = uuid.NewString()
	}
	rec, err := r.enqueue(ctx, UploadBatchKind, args, args.InsertOpts(), "")
	if err != nil {
		return Job{}, fmt.Errorf("insert upload batch: %w", err)
	}
	return jobFromRecord(rec), nil
}
