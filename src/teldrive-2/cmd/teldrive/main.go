package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/tgdrive/teldrive/v2/internal/app"
	"github.com/tgdrive/teldrive/v2/internal/config"
	"github.com/tgdrive/teldrive/v2/internal/logging"
	"github.com/tgdrive/teldrive/v2/internal/sysintegration"
)

var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

func main() {
	attachParentConsole()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := newRootCommand().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		reportStartupFailure(err)
		os.Exit(1)
	}
}

func newRootCommand() *cobra.Command {
	// Cobra's MousetrapHelpText defaults to a non-empty string: any Cobra binary
	// launched from explorer.exe prints "This is a command line tool. You need to
	// open cmd.exe and run it from there.", waits five seconds and exits before a
	// single line of this program runs.
	//
	// That is precisely how the portable bundle is meant to be started, so the
	// splash has to be switched off or double-clicking teldrive.exe -- the one
	// documented entry point -- dies on the launch screen. Launching from a shell
	// is unaffected either way, which is why the regression only shows up for the
	// people the bundle is built for.
	cobra.MousetrapHelpText = ""

	root := &cobra.Command{
		Use:           "teldrive",
		Short:         "Telegram-backed cloud storage server",
		SilenceUsage:  true,
		SilenceErrors: true,
		// Running the binary with no subcommand is how the portable build is started:
		// double-clicking teldrive.exe starts the embedded SQLite-backed server and
		// opens the browser, so the folder needs exactly one entry point.
		RunE: func(cmd *cobra.Command, _ []string) error {
			enableUTF8Console()
			out := cmd.OutOrStdout()
			if !consoleOutputAvailable() {
				out = io.Discard
			}
			quiet, _ := cmd.Flags().GetBool("autostart")
			if quiet {
				// Started by the Windows Run key: stay out of the way.
				minimizeConsoleWindow()
			}
			err := launchBundled(cmd.Context(), out, quiet)
			if err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "\n启动失败：%v\n", err)
				pauseWhenDoubleClicked(os.Stdin, out)
				return err
			}
			return nil
		},
	}
	root.AddCommand(newRunCommand(), newCheckCommand(), newVersionCommand(), newElevatedHelperCommand())
	root.Flags().Bool("autostart", false,
		"启动于登录时：最小化控制台窗口并且不打开浏览器（由开机自启项传入）")
	return root
}

func newRunCommand() *cobra.Command {
	loader := config.NewLoader()
	cmd := &cobra.Command{
		Use:     "run",
		Aliases: []string{"serve"},
		Short:   "Start the TelDrive server",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loader.Load(cmd.Flags())
			if err != nil {
				return err
			}
			if err := ensureDataDirForCLI(&cfg); err != nil {
				return err
			}
			// The vault, when this machine has one, replaces the secrets before
			// any of them is read.
			unlocked, err := app.UnlockVault(cmd.Context(), &cfg, nil)
			if err != nil {
				return err
			}
			logger, err := logging.NewLogger(os.Stdout, cfg.Logging.LogLevel, cfg.Logging.LogFormat)
			if err != nil {
				return err
			}
			slog.SetDefault(logger)
			application, err := app.New(cmd.Context(), cfg, app.Dependencies{Logger: logger, Version: buildVersion(), VaultKey: unlocked.Key, Desktop: shellBridge{}})
			if err != nil {
				return fmt.Errorf("initialize TelDrive: %w", err)
			}
			logger.Info("application.starting", "address", cfg.HTTP.Address, "version", buildVersion(), "commit", commit)
			if err := application.Run(cmd.Context()); err != nil && !errors.Is(err, context.Canceled) {
				logger.Error("application.stopped", "error", err)
				return err
			}
			logger.Info("application.stopped")
			return nil
		},
	}
	loader.RegisterFlags(cmd.Flags())
	return cmd
}

func newCheckCommand() *cobra.Command {
	loader := config.NewLoader()
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Validate configuration and initialize dependencies",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loader.Load(cmd.Flags())
			if err != nil {
				return err
			}
			if err := ensureDataDirForCLI(&cfg); err != nil {
				return err
			}
			// Check the configuration the server will actually use, which means
			// the sealed secrets rather than the plaintext they were copied from.
			unlocked, err := app.UnlockVault(cmd.Context(), &cfg, nil)
			if err != nil {
				return err
			}
			logger, err := logging.NewLogger(os.Stdout, cfg.Logging.LogLevel, cfg.Logging.LogFormat)
			if err != nil {
				return err
			}
			slog.SetDefault(logger)
			application, err := app.New(cmd.Context(), cfg, app.Dependencies{Logger: logger, Version: buildVersion(), VaultKey: unlocked.Key, Desktop: shellBridge{}})
			if err != nil {
				return fmt.Errorf("initialize TelDrive: %w", err)
			}
			if err := application.Close(); err != nil {
				return fmt.Errorf("close checked application: %w", err)
			}
			logger.Info("application.check.succeeded", "version", buildVersion())
			return nil
		},
	}
	loader.RegisterFlags(cmd.Flags())
	return cmd
}

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print build version information",
		Args:  cobra.NoArgs,
		Run: func(*cobra.Command, []string) {
			fmt.Printf("teldrive %s commit=%s built=%s\n", buildVersion(), commit, date)
		},
	}
}

// newElevatedHelperCommand is the short-lived process started with the UAC
// "runas" verb. It performs only the Windows-level changes that need
// administrator rights, then exits; the main Teldrive process stays normal.
func newElevatedHelperCommand() *cobra.Command {
	return &cobra.Command{
		Use:    "elevated-helper <task>",
		Short:  "Internal elevated helper for Windows integration",
		Hidden: true,
		Args:   cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch args[0] {
			case "webdav-prereq":
				return sysintegration.ApplyElevatedWebDAVFix(cmd.Context())
			default:
				return fmt.Errorf("unknown elevated helper task %q", args[0])
			}
		},
	}
}

func buildVersion() string {
	if version != "" && version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
