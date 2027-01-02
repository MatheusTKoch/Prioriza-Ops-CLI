package main

import (
	"context"
	"fmt"
	"os"

	"prioriza-ops-cli/assets"
	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/runner"
	"prioriza-ops-cli/internal/tui"
	"prioriza-ops-cli/internal/updater"
)

// version is overridden at build time with:
//
//	go build -ldflags "-X main.version=0.1.0"
//
// Local builds without ldflags stay "dev" so later stages can skip automatic update.
var version = "dev"

func main() {
	prepareConsole()
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "erro: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	if runner.EnsureElevated() == runner.ElevationExit {
		return nil
	}

	dataDir, err := config.UserDataDir()
	if err != nil {
		return err
	}

	cfg, err := config.LoadOrCreate(dataDir)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(cfg.LogsPath(dataDir), 0o755); err != nil {
		return fmt.Errorf("criar pasta de logs: %w", err)
	}

	if _, err := assets.PostgreSQLConf(); err != nil {
		return fmt.Errorf("asset postgresql.conf: %w", err)
	}
	if _, err := assets.PgHBAConf(); err != nil {
		return fmt.Errorf("asset pg_hba.conf: %w", err)
	}

	exePath, err := updater.CurrentExecutable()
	if err != nil {
		return err
	}
	_ = updater.RemoveLeftoverOld(nil, exePath)

	if !updater.IsDevVersion(version) {
		var startup updater.StartupResult
		_ = tui.RunUpdateSplash(func(report func(string)) {
			startup = updater.MaybeAutoUpdate(context.Background(), updater.StartupOptions{
				LocalVersion: version,
				ExePath:      exePath,
				Args:         os.Args,
				Progress:     report,
			})
		})
		if startup.RestartRequested {
			if err := updater.RestartProcess(exePath, os.Args); err != nil {
				return err
			}
			return nil
		}
	}

	return tui.Run(cfg, version)
}
