package main

import (
	"fmt"
	"os"

	"prioriza-ops-cli/assets"
	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/tui"
)

func main() {
	prepareConsole()
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "erro: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	dir, err := config.ExecutableDir()
	if err != nil {
		return err
	}

	cfg, err := config.LoadOrCreate(dir)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(cfg.LogsPath(dir), 0o755); err != nil {
		return fmt.Errorf("criar pasta de logs: %w", err)
	}

	if _, err := assets.PostgreSQLConf(); err != nil {
		return fmt.Errorf("asset postgresql.conf: %w", err)
	}
	if _, err := assets.PgHBAConf(); err != nil {
		return fmt.Errorf("asset pg_hba.conf: %w", err)
	}

	return tui.Run(cfg)
}
