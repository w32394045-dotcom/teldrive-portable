package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/pflag"

	"github.com/tgdrive/teldrive/v2/internal/app"
	"github.com/tgdrive/teldrive/v2/internal/bundled"
	"github.com/tgdrive/teldrive/v2/internal/config"
	"github.com/tgdrive/teldrive/v2/internal/datadir"
	"github.com/tgdrive/teldrive/v2/internal/desktop"
	"github.com/tgdrive/teldrive/v2/internal/logging"
	"github.com/tgdrive/teldrive/v2/internal/pgimport"
	"github.com/tgdrive/teldrive/v2/internal/tray"
)

// pauseEnv disables the interactive pause, for scripted runs and tests.
const pauseEnv = "TELDRIVE_NO_PAUSE"

// shellBridge gives the web UI the two native actions a browser cannot do by
// itself: picking a folder on this computer (for "save to this computer").
type shellBridge struct{}

func (shellBridge) ChooseFolder(title, initial string) (string, bool) {
	return desktop.ChooseFolder(title, initial)
}

func (shellBridge) ChooseFiles(title, initial string) ([]string, error) {
	return desktop.ChooseFiles(title, initial)
}

// launchBundled starts Teldrive from teldrive.exe regardless of where the
// executable sits: it makes sure the fixed data directory has a config and
// keys, opens the SQLite database (creating it only when absent), starts the
// HTTP server and opens the default browser once the server answers.
//
// quiet is set when the launch comes from the login autostart entry: the
// console is minimised and no browser is opened.
func launchBundled(ctx context.Context, out io.Writer, quiet bool) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	exeDir := filepath.Dir(executable)
	layout, _ := bundled.Detect(exeDir)
	dataDir := layout.DataDir
	if err := datadir.Set(dataDir); err != nil {
		return fmt.Errorf("无法创建数据目录 %s：%w", dataDir, err)
	}
	for _, sub := range []string{"logs", "backups", "tmp"} {
		if err := os.MkdirAll(filepath.Join(dataDir, sub), 0o755); err != nil {
			return fmt.Errorf("无法创建数据子目录 %s：%w", filepath.Join(dataDir, sub), err)
		}
	}

	// Existing settings from an older portable bundle sit next to the exe (or in
	// the working directory). They are copied into the data directory once;
	// signing-key/data-key travel with them so old data stays readable.
	workingDir, _ := os.Getwd()
	legacyRoots := pgimport.DiscoverLegacyBundles(exeDir)
	// On a fresh install, adopt the config (and its data-key) of the same old
	// bundle whose database actually holds data. Each v2 extraction had its own
	// random keys, so mixing bundles would make stored sessions unreadable.
	if _, statErr := os.Stat(layout.ConfigPath); os.IsNotExist(statErr) && len(legacyRoots) > 0 {
		if preferred := pgimport.ChooseLegacySource(ctx, legacyRoots, dataDir, nil); preferred != "" {
			reordered := []string{preferred}
			for _, root := range legacyRoots {
				if root != preferred {
					reordered = append(reordered, root)
				}
			}
			legacyRoots = reordered
		}
	}
	configCandidates := []string{}
	if len(legacyRoots) > 0 {
		configCandidates = append(configCandidates, filepath.Join(legacyRoots[0], "config.toml"))
	}
	configCandidates = append(configCandidates,
		filepath.Join(exeDir, "config.toml"),
		filepath.Join(workingDir, "config.toml"),
	)
	for _, root := range legacyRoots[1:] {
		configCandidates = append(configCandidates, filepath.Join(root, "config.toml"))
	}
	configState, err := bundled.EnsureConfig(layout.ConfigPath, configCandidates...)
	if err != nil {
		return err
	}
	if configState == "migrated" {
		logMessage := "已沿用旧版配置（复制到数据目录），旧文件保持不动。"
		if !quiet {
			fmt.Fprintln(out, logMessage)
		}
	}
	generated, err := bundled.EnsureKeys(layout.ConfigPath)
	if err != nil {
		return err
	}

	cfg, err := loadBundleConfig(layout.ConfigPath)
	if err != nil {
		return fmt.Errorf("读取配置失败：%w", err)
	}
	cfg.DataDir = dataDir
	cfg.Database.Path = filepath.Join(dataDir, "teldrive.db")
	if cfg.Telegram.Backend == "filesystem" && cfg.Telegram.LocalRoot != "" && !filepath.IsAbs(cfg.Telegram.LocalRoot) {
		cfg.Telegram.LocalRoot = filepath.Join(dataDir, "local-telegram")
	}
	unlocked, err := app.UnlockVault(ctx, &cfg, nil)
	if err != nil {
		return err
	}

	logSink, err := logging.NewRotatingFile(filepath.Join(dataDir, "logs", "teldrive.log"), 10<<20, 5)
	if err != nil {
		return err
	}
	defer logSink.Close()
	var logWriter io.Writer = logSink
	if !quiet {
		logWriter = io.MultiWriter(logSink, out)
	}
	logger, err := logging.NewLogger(logWriter, cfg.Logging.LogLevel, cfg.Logging.LogFormat)
	if err != nil {
		return err
	}
	slog.SetDefault(logger)

	launcher := bundled.New(layout, out, logger)
	launcher.SetHTTPAddress(cfg.HTTP.Address)

	// A second double-click must find the running server instead of starting a
	// rival one; it only opens the browser page.
	if running := launcher.RunningAddress(ctx); running != "" {
		if quiet {
			return nil
		}
		fmt.Fprintf(out, "Teldrive 已经在运行，正在打开 %s\n", running)
		return bundled.OpenBrowser(running)
	}
	address, err := launcher.SelectAddress(ctx)
	if err != nil {
		return err
	}
	cfg.HTTP.Address = address
	serverURL := launcher.ServerURL()

	if !quiet {
		fmt.Fprintln(out, "------------------------------------------------------------")
		fmt.Fprintf(out, "  Teldrive %s\n", buildVersion())
		fmt.Fprintf(out, "  本机地址：%s\n", serverURL)
		fmt.Fprintf(out, "  数据目录：%s\n", dataDir)
		fmt.Fprintln(out, "  浏览器稍后会自动打开；按 Ctrl+C 或关闭本窗口即可停止服务。")
		if generated {
			fmt.Fprintln(out, "  首次运行：已生成随机的签名密钥与数据密钥。")
		}
		fmt.Fprintln(out, "------------------------------------------------------------")
	}

	// First run after upgrading from v2.x: if an old portable bundle with a
	// PostgreSQL cluster exists, copy its rows into the fresh SQLite database.
	// The original cluster is never modified (a temporary copy is started on a
	// private port, read, and stopped). Failure is logged, never fatal.
	if report, importErr := pgimport.MaybeAutoImport(ctx, dataDir, legacyRoots, logger); importErr != nil {
		logger.Warn("legacy_import.not_imported", "error", importErr)
		if !quiet {
			fmt.Fprintln(out, "提示：发现旧版数据，但自动导入未完成；本次将以新数据库启动。详情见日志。")
		}
	} else if report != nil {
		logger.Info("legacy_import.report", "counts", report.Counts, "source", report.Source)
		if !quiet {
			fmt.Fprintf(out, "已从旧版导入数据：用户 %d、文件 %d、分片 %d。旧目录保持原样。\n",
				report.Counts["users"], report.Counts["files"], report.Counts["file_parts"])
		}
	}

	application, err := app.New(ctx, cfg, app.Dependencies{
		Logger: logger, Version: buildVersion(), VaultKey: unlocked.Key, Desktop: shellBridge{},
	})
	if err != nil {
		return fmt.Errorf("初始化 Teldrive 失败：%w（日志：%s）", err, logSink.Path())
	}
	appCtx, stopApp := context.WithCancel(ctx)
	defer stopApp()
	var trayHandle *tray.Tray
	if tray.Supported() {
		trayHandle, err = tray.Start(tray.Options{
			URL: serverURL,
			Open: func() error {
				if err := bundled.OpenBrowser(serverURL); err != nil {
					logger.Warn("tray.browser.open_failed", "error", err, "url", serverURL)
					return err
				}
				return nil
			},
			Copy: func() error {
				if err := desktop.CopyToClipboard(serverURL); err != nil {
					logger.Warn("tray.link.copy_failed", "error", err)
					return err
				}
				logger.Info("tray.link.copied", "url", serverURL)
				return nil
			},
			Quit: stopApp,
		})
		if err != nil {
			logger.Warn("tray.start_failed", "error", err)
		} else {
			logger.Info("tray.started", "url", serverURL)
			defer trayHandle.Close()
		}
	}
	logger.Info("application.starting", "address", cfg.HTTP.Address, "version", buildVersion(), "commit", commit)
	if !quiet {
		go launcher.OpenBrowserWhenReady(appCtx, serverURL)
	}
	if err := application.Run(appCtx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	logger.Info("application.stopped")
	if !quiet {
		fmt.Fprintln(out, "Teldrive 已停止。")
	}
	return nil
}

// loadBundleConfig loads the data directory's config.toml through the same
// loader the `run` subcommand uses, so every option keeps working.
func loadBundleConfig(configPath string) (config.Config, error) {
	flags := pflag.NewFlagSet("teldrive", pflag.ContinueOnError)
	loader := config.NewLoader()
	loader.RegisterFlags(flags)
	if err := flags.Set("config", configPath); err != nil {
		return config.Config{}, err
	}
	return loader.Load(flags)
}

// pauseWhenDoubleClicked keeps the console window open when the binary was
// launched by double-clicking it (stdin is then the console) so the output above
// can actually be read; Windows closes the window the moment the process exits.
func pauseWhenDoubleClicked(in *os.File, out io.Writer) {
	if os.Getenv(pauseEnv) == "1" {
		return
	}
	info, err := in.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return
	}
	fmt.Fprint(out, "\n按回车键关闭此窗口 ... ")
	buf := make([]byte, 1)
	_, _ = in.Read(buf)
}

// ensureDataDirForCLI pins the data directory for run/check so vault and
// settings files resolve to the same fixed location as the launcher.
func ensureDataDirForCLI(cfg *config.Config) error {
	if strings.TrimSpace(cfg.DataDir) == "" {
		cfg.DataDir = datadir.Default()
	}
	return datadir.Set(cfg.DataDir)
}
