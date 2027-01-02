package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	api "github.com/tgdrive/teldrive/v2/internal/api"
	"github.com/tgdrive/teldrive/v2/internal/authn"
	"github.com/tgdrive/teldrive/v2/internal/backup"
	"github.com/tgdrive/teldrive/v2/internal/bots"
	"github.com/tgdrive/teldrive/v2/internal/cache"
	"github.com/tgdrive/teldrive/v2/internal/catalog"
	"github.com/tgdrive/teldrive/v2/internal/channels"
	"github.com/tgdrive/teldrive/v2/internal/config"
	tddb "github.com/tgdrive/teldrive/v2/internal/database"
	"github.com/tgdrive/teldrive/v2/internal/datadir"
	"github.com/tgdrive/teldrive/v2/internal/db/sqlcgen"
	"github.com/tgdrive/teldrive/v2/internal/desktop"
	userevents "github.com/tgdrive/teldrive/v2/internal/events"
	"github.com/tgdrive/teldrive/v2/internal/fileops"
	"github.com/tgdrive/teldrive/v2/internal/health"
	"github.com/tgdrive/teldrive/v2/internal/jobs"
	"github.com/tgdrive/teldrive/v2/internal/lanaccess"
	"github.com/tgdrive/teldrive/v2/internal/secureblob"
	"github.com/tgdrive/teldrive/v2/internal/shares"
	"github.com/tgdrive/teldrive/v2/internal/telegramstore"
	"github.com/tgdrive/teldrive/v2/internal/transfer"
	"github.com/tgdrive/teldrive/v2/internal/uploads"
	"github.com/tgdrive/teldrive/v2/internal/vault"
)

var (
	ErrInvalidDependencies = errors.New("invalid application dependencies")
	ErrAlreadyRunning      = errors.New("application is already running")
)

type Dependencies struct {
	Storage       telegramstore.Storage
	Authenticator api.Authenticator
	Logger        *slog.Logger
	Version       string
	// VaultKey is the key that opened this machine's settings vault, when it has
	// one. A snapshot may carry it so a rebuilt machine can read the secrets the
	// snapshot also carries.
	VaultKey string
	// Desktop is the native shell, when the drive was started inside one. It is
	// how the page can ask for a folder on this computer, and how the settings
	// page learns that saving to this computer is even possible.
	Desktop DesktopBridge
}

type App struct {
	config            config.Config
	pool              *tddb.Pool
	http              *http.Server
	lanHTTPS          *lanHTTPS
	jobs              *jobs.Runtime
	events            *userevents.Service
	telegramDownloads *telegramstore.DownloadClientPool
	globalCache       cache.Cacher
	logger            *slog.Logger
	// syncBackupSchedule reconciles the periodic backup job with the saved
	// settings. It is a field rather than a method because it closes over the
	// store and the runtime, and it only runs once the workers are live.
	syncBackupSchedule func(ctx context.Context) error
	// reconnectMount restores a previously configured WebDAV drive mapping once
	// the HTTP server is live again (reboot, upgrade, port change).
	reconnectMount func(ctx context.Context)

	mu      sync.Mutex
	running bool
	closed  bool
}

// New builds the complete v2 backend. It upgrades legacy databases and runs all
// TelDrive, River, and RiverPro migrations before opening the long-lived pool.
func New(ctx context.Context, cfg config.Config, dependencies Dependencies) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	// One non-nil logger for the whole construction path: both the migration
	// report and the startup schedule reconciliation log through it.
	logger := dependencies.Logger
	if logger == nil {
		logger = slog.Default()
	}
	if err := datadir.Set(cfg.DataDir); err != nil {
		return nil, fmt.Errorf("prepare data directory: %w", err)
	}
	dbConfig := cfg.Database
	if strings.TrimSpace(dbConfig.Path) == "" {
		dbConfig.Path = filepath.Join(datadir.Dir(), "teldrive.db")
	}
	if dbConfig.MaxReaders <= 0 {
		dbConfig.MaxReaders = 8
	}
	if dbConfig.BusyTimeout <= 0 {
		dbConfig.BusyTimeout = 10 * time.Second
	}
	pool, err := tddb.Open(ctx, dbConfig)
	if err != nil {
		return nil, fmt.Errorf("open SQLite database: %w", err)
	}
	cleanupPool := true
	defer func() {
		if cleanupPool {
			pool.Close()
		}
	}()
	if err := tddb.Migrate(ctx, pool, filepath.Join(datadir.Dir(), "backups"), logger); err != nil {
		return nil, fmt.Errorf("migrate application database: %w", err)
	}
	logger.Info("database.ready", "path", dbConfig.Path, "schema_version", tddb.LatestSchemaVersion())
	secureCipher, err := secureblob.New(cfg.Security.DataKey)
	if err != nil {
		return nil, fmt.Errorf("create secure data cipher: %w", err)
	}
	// One bounded process-local cache is shared by domains, while each domain
	// owns its key policy and explicit post-commit invalidation rules.
	globalCache := cache.NewMemoryCache(int(cfg.Cache.Memory.Size))
	cleanupGlobalCache := true
	defer func() {
		if cleanupGlobalCache {
			globalCache.Close()
		}
	}()
	telegram, err := buildTelegramComponents(cfg, pool, secureCipher, dependencies.Logger, dependencies.Storage, globalCache)
	if err != nil {
		return nil, err
	}
	cleanupTelegramDownloads := telegram.downloadClients != nil
	defer func() {
		if cleanupTelegramDownloads {
			closeCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
			defer cancel()
			_ = telegram.downloadClients.Close(closeCtx)
		}
	}()
	authService, err := authn.NewService(pool, secureCipher, telegram.login, authn.Config{
		SigningKey: cfg.Security.SigningKey, Issuer: cfg.Security.Issuer,
		AllowedUsers:   cfg.Security.AllowedUsers,
		AccessTokenTTL: cfg.Security.AccessTokenTTL, RefreshTokenTTL: cfg.Security.RefreshTokenTTL,
		LoginFlowTTL: cfg.Security.LoginFlowTTL,
	})
	if err != nil {
		return nil, fmt.Errorf("create authentication service: %w", err)
	}
	storage := telegram.storage
	telegramAccount := telegram.account
	authenticator := dependencies.Authenticator
	if authenticator == nil {
		authenticator = authService
	}

	eventService, err := userevents.NewService(pool, dependencies.Logger, userevents.Config{
		BatchSize:             int32(cfg.Events.BatchSize),
		MaxConnectionsPerUser: cfg.Events.MaxConnectionsPerUser,
		Heartbeat:             cfg.Events.Heartbeat,
		WriteTimeout:          cfg.Events.WriteTimeout,
		TicketTTL:             cfg.Events.TicketTTL,
		CleanupInterval:       cfg.Events.CleanupInterval,
		ConnectTimeout:        cfg.Events.ConnectTimeout,
		PingInterval:          cfg.Events.PingInterval,
		ReconnectMin:          cfg.Events.ReconnectMin,
		ReconnectMax:          cfg.Events.ReconnectMax,
	})
	if err != nil {
		return nil, fmt.Errorf("create event service: %w", err)
	}
	botService, err := bots.NewService(pool, secureCipher, telegram.verifier)
	if err != nil {
		return nil, fmt.Errorf("create bot service: %w", err)
	}
	catalogService := catalog.NewService(pool, globalCache)
	uploadService := uploads.NewService(pool, cfg.Uploads.SessionTTL)
	uploadService.SetCacheInvalidator(catalogService)
	channelService := channels.NewService(pool, channels.TelegramCreator{Storage: storage}, channels.Config{
		PartLimit: cfg.Telegram.ChannelPartLimit, AutoCreate: cfg.Telegram.AutoChannelCreate,
		NamePrefix: cfg.Telegram.ChannelNamePrefix,
	})
	keys := make(transfer.StaticKeyProvider, len(cfg.Encryption.Keys))
	maps.Copy(keys, cfg.Encryption.Keys)
	uploadPipeline := transfer.NewPipeline(uploadService, channelService, storage, keys, transfer.Config{
		UploadThreads: cfg.Telegram.UploadThreads, RandomizePartNames: cfg.Telegram.RandomizePartNames,
		DisableHashing: !cfg.Uploads.HashingEnabled,
	})
	downloader := transfer.NewDownloader(catalogService, storage, keys)
	fileService, err := fileops.NewService(pool, catalogService, channelService, storage)
	if err != nil {
		return nil, fmt.Errorf("create file operations service: %w", err)
	}
	shareService, err := shares.NewService(pool, catalogService)
	if err != nil {
		return nil, fmt.Errorf("create share service: %w", err)
	}
	healthService := health.NewService(dependencies.Version, pool)
	// The snapshot store and service are built before the job runtime because the
	// backup worker is a thin wrapper around this same service.
	backupStore, err := newBackupStore(dependencies.Logger)
	if err != nil {
		return nil, err
	}
	backupService := backup.NewService(sqlcgen.New(pool), storage, backupStore, dependencies.Logger)
	// The server-managed keys live in the configuration rather than the database,
	// so the composition root is the only place that can hand them over.
	backupService.SetSecrets(backupSecrets(cfg))
	// The vault key travels with the secrets, but only reaches a snapshot when
	// the settings ask for it and the snapshot is sealed.
	backupService.SetVaultKey(dependencies.VaultKey)
	jobRuntime, err := jobs.NewRuntimeWithBackup(
		pool, storage, "main", botService, secureCipher, cfg.Uploads.SessionTTL,
		jobs.UploaderServices{Catalog: catalogService, Uploads: uploadService, Pipeline: uploadPipeline, ActiveKeyVersion: cfg.Encryption.ActiveKeyVersion, LocalImportRoots: cfg.Uploads.LocalImportRoots},
		backupService,
		fileService,
	)
	if err != nil {
		return nil, fmt.Errorf("create job runtime: %w", err)
	}
	handler := api.NewHandler(
		catalogService, uploadService, uploadPipeline, downloader, healthService,
		cfg.Encryption.ActiveKeyVersion, eventService,
	).ConfigureDomains(authService, botService, channelService, fileService, shareService, telegramAccount).
		ConfigureJobs(jobRuntime)
	// The local-network registry is loaded before the API is built: an approved
	// device authenticates through it, so it has to exist before anything can be
	// asked who a caller is.
	lanStore := lanaccess.NewStore(lanaccess.DefaultPath(filepath.Dir(backupStore.Path())), dependencies.Logger)
	if err := lanStore.Load(); err != nil {
		return nil, err
	}
	// Reaching the network is a choice, and it is recorded rather than inferred
	// from the bind address: a wildcard bind that nobody meant is exactly the
	// accident this feature exists to prevent.
	if lanStore.NetworkEnabled() {
		cfg.HTTP.Address = widenToNetwork(cfg.HTTP.Address)
		if logger.Enabled(ctx, slog.LevelInfo) {
			logger.Info("lan.network_enabled", "address", cfg.HTTP.Address)
		}
	}
	// An approved device borrows this machine's session. Wrapping the real
	// authenticator rather than replacing it keeps the browser session and the
	// API keys working exactly as before: anything this does not recognise is
	// passed straight through.
	authenticator = &deviceAuthenticator{inner: authenticator, devices: lanStore, logger: logger}
	httpServer, err := api.NewServer(handler, api.NewSecurity(authenticator, eventService))
	if err != nil {
		return nil, fmt.Errorf("create generated HTTP server: %w", err)
	}
	apiServer := apiDeviceCredential(httpServer, lanStore)
	webUI, err := newWebUIHandler()
	if err != nil {
		return nil, fmt.Errorf("configure web UI: %w", err)
	}
	mux := chi.NewRouter()
	requestSecurity, err := newRequestSecurity(cfg.HTTP.TrustedProxies)
	if err != nil {
		return nil, fmt.Errorf("configure trusted proxies: %w", err)
	}
	configStore, err := newConfigStore(dependencies.Logger)
	if err != nil {
		return nil, err
	}
	backupHandler, err := newBackupHandler(backupConfig{
		service:     backupService,
		restorer:    backup.NewRestorer(pool, dependencies.Logger),
		store:       backupStore,
		scheduler:   jobRuntime,
		authService: authService,
		devices:     lanStore,
		logger:      dependencies.Logger,
		// The page needs to know whether there is anything to include before it
		// offers a switch that would otherwise do nothing.
		secretsAvailable: backupSecrets(cfg) != nil,
	})
	if err != nil {
		return nil, fmt.Errorf("configure backups: %w", err)
	}
	vaultHandler, err := newVaultHandler(vaultConfig{
		store:       vault.NewStore(datadir.Dir(), dependencies.Logger),
		cfg:         cfg,
		authService: authService,
		devices:     lanStore,
		logger:      dependencies.Logger,
	})
	if err != nil {
		return nil, fmt.Errorf("configure settings vault: %w", err)
	}
	// The local-network registry is loaded before the handler is built, because
	// it is read on every request that arrives from the network.
	lanHandler, err := newLANHandler(lanConfig{
		store:       lanStore,
		authService: authService,
		logger:      dependencies.Logger,
		// Whether this process is actually listening for the network, so a
		// change on the page can say honestly that it needs a restart.
		boundToNetwork: boundToNetwork(cfg.HTTP.Address),
		dataDir:        datadir.Dir(),
	})
	if err != nil {
		return nil, fmt.Errorf("configure local-network access: %w", err)
	}
	// The shell's preferences - where a save goes, whether to ask every time -
	// live with the rest of this machine's data, next to the database.
	desktopStore := desktop.NewSettingsStore(datadir.Dir())
	if err := desktopStore.Load(); err != nil {
		logger.Warn("desktop.settings", "error", err)
	}
	desktopHandler, err := newDesktopHandler(desktopConfig{
		store:       desktopStore,
		shell:       dependencies.Desktop,
		downloader:  downloader,
		authService: authService,
		devices:     lanStore,
		jobs:        jobRuntime,
		catalog:     catalogService,
		logger:      dependencies.Logger,
	})
	if err != nil {
		return nil, fmt.Errorf("configure the desktop integration: %w", err)
	}
	extras, err := newExtraAPI(extraAPIConfig{
		catalogService:   catalogService,
		uploadService:    uploadService,
		pipeline:         uploadPipeline,
		downloader:       downloader,
		authService:      authService,
		configStore:      configStore,
		backupHandler:    backupHandler,
		vaultHandler:     vaultHandler,
		lanHandler:       lanHandler,
		lan:              lanStore,
		desktopHandler:   desktopHandler,
		playbackSettings: telegram.playbackSettings,
		desktop:          dependencies.Desktop != nil,
		httpAddress:      cfg.HTTP.Address,
		dataDir:          datadir.Dir(),
		logger:           dependencies.Logger,
	})
	if err != nil {
		return nil, fmt.Errorf("configure webdav: %w", err)
	}
	routeApplication(mux, requestSecurity.middleware(browserCSRFMiddleware(sessionRenewalMiddleware(authService, apiServer))), webUI)
	// The DAV tree and the OS integration endpoints are dispatched ahead of the
	// mux (chi answers unknown HTTP methods with 405), and that dispatch carries
	// the request-id and access-log middleware the mux would otherwise apply.
	rootHandler := extras.wrap(mux, requestSecurity, dependencies.Logger)
	// The device cookie is also presented under the normal session-cookie name
	// to the few hand-written handlers that still read it directly. The identity
	// is resolved by the device-aware authenticator; no extra sign-in happens.
	rootHandler = deviceSessionCookieBridge(rootHandler, lanStore)
	// The guard sits outside everything: it decides whether a request from
	// another machine may reach the API at all, before any of it runs.
	rootHandler = &networkGuard{devices: lanStore, next: rootHandler, logger: logger}
	application := &App{
		config:            cfg,
		pool:              pool,
		jobs:              jobRuntime,
		events:            eventService,
		telegramDownloads: telegram.downloadClients,
		globalCache:       globalCache,
		logger:            logger,
		lanHTTPS:          newLANHTTPS(lanStore, datadir.Dir(), logger),
		http: &http.Server{
			Addr:              cfg.HTTP.Address,
			Handler:           rootHandler,
			ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
			ReadTimeout:       cfg.HTTP.ReadTimeout,
			WriteTimeout:      cfg.HTTP.WriteTimeout,
			IdleTimeout:       cfg.HTTP.IdleTimeout,
		},
	}
	// The schedule lives in River, but which schedule it should be lives in the
	// settings file, so the two have to be reconciled after every start.
	application.syncBackupSchedule = func(ctx context.Context) error {
		settings := backupStore.Settings()
		if settings.OwnerUserID <= 0 {
			if settings.Enabled {
				logger.Warn("backup.schedule.skipped",
					"reason", "backups are enabled but no owner is recorded; save the backup settings once to fix it")
			}
			return nil
		}
		return jobRuntime.SyncBackupPeriodicJob(ctx, settings.Enabled, backupStore.Interval(), settings.OwnerUserID)
	}
	if system, ok := extras.system.(*systemHandler); ok {
		application.reconnectMount = system.reconnectMount
	}
	cleanupPool = false
	cleanupTelegramDownloads = false
	cleanupGlobalCache = false
	return application, nil
}

// boundToNetwork reports whether an address will accept connections from the
// local network, which is what makes "restart required" a statement of fact.
func boundToNetwork(address string) bool {
	host, _, err := net.SplitHostPort(strings.TrimSpace(address))
	if err != nil {
		return false
	}
	switch strings.ToLower(strings.Trim(host, "[]")) {
	case "", "0.0.0.0", "::":
		return true
	default:
		return false
	}
}

// widenToNetwork turns a loopback bind into one the local network can reach.
//
// Only a loopback address is widened. An operator who wrote a specific address
// into the configuration meant it, and quietly overriding that would be a
// surprise of exactly the kind this feature must not produce.
func widenToNetwork(address string) string {
	host, port, err := net.SplitHostPort(strings.TrimSpace(address))
	if err != nil {
		return address
	}
	switch strings.ToLower(strings.Trim(host, "[]")) {
	case "127.0.0.1", "localhost", "::1":
		return net.JoinHostPort("0.0.0.0", port)
	default:
		return address
	}
}

func expandHomePath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return home, nil
	}
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, path[2:]), nil
	}
	if strings.HasPrefix(path, "~") {
		return "", fmt.Errorf("unsupported home-relative path %q", path)
	}
	return path, nil
}

func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
		if requestID == "" {
			requestID = uuid.NewString()
		}
		ctx := context.WithValue(r.Context(), middleware.RequestIDKey, requestID)
		w.Header().Set("X-Request-ID", requestID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (a *App) Handler() http.Handler {
	if a == nil || a.http == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "application is not configured", http.StatusServiceUnavailable)
		})
	}
	return a.http.Handler
}

func (a *App) Pool() *tddb.Pool {
	if a == nil {
		return nil
	}
	return a.pool
}

func (a *App) Cache() cache.Cacher {
	if a == nil {
		return nil
	}
	return a.globalCache
}

// Run binds the configured address and owns the full server lifecycle until the
// context is cancelled or the HTTP server fails. It never searches for another
// port, which prevents production deployments from silently becoming unreachable.
func (a *App) Run(ctx context.Context) error {
	if a == nil || a.http == nil || a.jobs == nil || a.events == nil || a.pool == nil {
		return ErrInvalidDependencies
	}
	listener, err := net.Listen("tcp", a.config.HTTP.Address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", a.config.HTTP.Address, err)
	}
	return a.Serve(ctx, listener)
}

// Serve is Run with a caller-provided listener, which makes lifecycle behavior
// deterministic in tests and supports socket activation.
func (a *App) Serve(ctx context.Context, listener net.Listener) error {
	if a == nil || a.http == nil || a.jobs == nil || a.events == nil || a.pool == nil || listener == nil {
		return ErrInvalidDependencies
	}
	a.mu.Lock()
	if a.running {
		a.mu.Unlock()
		return ErrAlreadyRunning
	}
	if a.closed {
		a.mu.Unlock()
		return errors.New("application is closed")
	}
	a.running = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.running = false
		a.mu.Unlock()
	}()

	if err := a.events.Start(ctx); err != nil {
		_ = listener.Close()
		return fmt.Errorf("start event service: %w", err)
	}
	if a.config.Jobs.RunWorkers {
		if err := a.jobs.Start(ctx); err != nil {
			_ = listener.Close()
			closeCtx, cancel := context.WithTimeout(context.Background(), a.config.HTTP.ShutdownTimeout)
			defer cancel()
			return errors.Join(err, a.events.Close(closeCtx))
		}
		// Reconcile the backup schedule now that the client is live. A failure
		// here is logged rather than fatal: the server is otherwise healthy and
		// saving the backup settings again repairs the schedule.
		if a.syncBackupSchedule != nil {
			if err := a.syncBackupSchedule(ctx); err != nil {
				startupLogger := a.logger
				if startupLogger == nil {
					startupLogger = slog.Default()
				}
				startupLogger.Error("backup.schedule.startup_failed", "error", err)
			}
		}
	}
	if a.reconnectMount != nil {
		go func() {
			reconnectCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
			defer cancel()
			a.reconnectMount(reconnectCtx)
		}()
	}
	if a.lanHTTPS != nil {
		if err := a.lanHTTPS.Start(ctx, a.http.Handler, a.config.HTTP.Address); err != nil {
			startupLogger := a.logger
			if startupLogger == nil {
				startupLogger = slog.Default()
			}
			startupLogger.Warn("lan.https_unavailable", "error", err)
		}
	}
	a.http.BaseContext = func(net.Listener) context.Context { return ctx }
	serveErrors := make(chan error, 1)
	go func() {
		err := a.http.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		serveErrors <- err
	}()

	select {
	case err := <-serveErrors:
		shutdownCtx, cancel := context.WithTimeout(context.Background(), a.config.HTTP.ShutdownTimeout)
		defer cancel()
		return errors.Join(err, a.Shutdown(shutdownCtx))
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), a.config.HTTP.ShutdownTimeout)
		defer cancel()
		shutdownErr := a.Shutdown(shutdownCtx)
		serveErr := <-serveErrors
		return errors.Join(shutdownErr, serveErr)
	}
}

// Shutdown stops long-lived SSE handlers, closes HTTP and warm Telegram download clients,
// drains RiverPro workers, and finally closes PostgreSQL. It is safe to call repeatedly.
func (a *App) Shutdown(ctx context.Context) error {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil
	}
	a.closed = true
	a.mu.Unlock()

	var result error
	if a.events != nil {
		result = errors.Join(result, a.events.Close(ctx))
	}
	if a.lanHTTPS != nil {
		result = errors.Join(result, a.lanHTTPS.Shutdown(ctx))
	}
	if a.http != nil {
		result = errors.Join(result, a.http.Shutdown(ctx))
	}
	if a.telegramDownloads != nil {
		result = errors.Join(result, a.telegramDownloads.Close(ctx))
	}
	if a.jobs != nil {
		if err := a.jobs.Stop(ctx); err != nil && !errors.Is(err, jobs.ErrRuntimeNotConfigured) {
			result = errors.Join(result, err)
		}
	}
	if closer, ok := a.globalCache.(interface{ Close() }); ok {
		closer.Close()
	}
	if a.pool != nil {
		a.pool.Close()
	}
	return result
}

// Close provides a bounded non-request-context shutdown for callers that use
// App as a resource rather than running Serve directly.
func (a *App) Close() error {
	if a == nil {
		return nil
	}
	timeout := a.config.HTTP.ShutdownTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return a.Shutdown(ctx)
}
