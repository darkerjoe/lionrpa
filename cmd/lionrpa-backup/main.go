// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: cmd/lionrpa-backup
// +----------------------------------------------------------------------
// Command lionrpa-backup creates a verified offline snapshot of LionRPA data.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"strings"

	coreconfig "github.com/darkerjoe/lionrpa/config"
	"github.com/darkerjoe/lionrpa/ops/backup"
)

func main() {
	rpaConfigPath := flag.String("rpa-config", "", "path to RPA runtime JSON config")
	output := flag.String("output", "", "new backup directory")
	skipBrowser := flag.Bool("skip-browser", false, "do not back up browser profiles")
	flag.Parse()
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)
	if err := run(*rpaConfigPath, *output, *skipBrowser, logger); err != nil {
		logger.Error("backup failed", "error", err)
		os.Exit(1)
	}
}

func run(rpaConfigPath, output string, skipBrowser bool, logger *slog.Logger) error {
	if strings.TrimSpace(rpaConfigPath) == "" {
		return errors.New("-rpa-config is required")
	}
	if strings.TrimSpace(output) == "" {
		return errors.New("-output is required")
	}
	cfg, err := coreconfig.LoadFile(rpaConfigPath)
	if err != nil {
		return err
	}
	manifest, err := backup.Create(context.Background(), backup.Options{
		Sources: sourcesFromConfig(cfg, skipBrowser),
		Output:  output,
	})
	if err != nil {
		return err
	}
	logger.Info("backup completed",
		"output", output,
		"files", len(manifest.Files),
		"roots", len(manifest.Roots),
		"warnings", len(manifest.Warnings),
	)
	for _, warning := range manifest.Warnings {
		logger.Warn("backup warning", "detail", warning)
	}
	return nil
}

func sourcesFromConfig(cfg coreconfig.File, skipBrowser bool) backup.Sources {
	return backup.Sources{
		AccountRoot:  cfg.Account.StoreRoot,
		TasksRoot:    cfg.Tasks.StoreRoot,
		DatasetsRoot: cfg.Datasets.StoreRoot,
		BrowserRoot:  cfg.Browser.UserDataRoot,
		AuditPath:    cfg.API.AuditPath,
		SkipBrowser:  skipBrowser,
	}
}
