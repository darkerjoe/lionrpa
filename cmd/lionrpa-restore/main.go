// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: cmd/lionrpa-restore
// +----------------------------------------------------------------------
// Command lionrpa-restore verifies and restores a LionRPA backup directory.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"

	coreconfig "github.com/darkerjoe/lionrpa/config"
	"github.com/darkerjoe/lionrpa/ops/backup"
)

func main() {
	rpaConfigPath := flag.String("rpa-config", "", "path to RPA runtime JSON config")
	backupDir := flag.String("backup", "", "backup directory created by lionrpa-backup")
	force := flag.Bool("force", false, "replace existing non-empty targets")
	flag.Parse()
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)
	if err := run(*rpaConfigPath, *backupDir, *force, logger); err != nil {
		logger.Error("restore failed", "error", err)
		os.Exit(1)
	}
}

func run(rpaConfigPath, backupDir string, force bool, logger *slog.Logger) error {
	if strings.TrimSpace(rpaConfigPath) == "" {
		return errors.New("-rpa-config is required")
	}
	if strings.TrimSpace(backupDir) == "" {
		return errors.New("-backup is required")
	}
	cfg, err := coreconfig.LoadFile(rpaConfigPath)
	if err != nil {
		return err
	}
	manifest, err := backup.Restore(context.Background(), backup.RestoreOptions{
		Sources: backup.Sources{
			AccountRoot:  cfg.Account.StoreRoot,
			TasksRoot:    cfg.Tasks.StoreRoot,
			DatasetsRoot: cfg.Datasets.StoreRoot,
			BrowserRoot:  cfg.Browser.UserDataRoot,
			AuditPath:    cfg.API.AuditPath,
		},
		BackupDir: backupDir,
		Force:     force,
	})
	if err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	logger.Info("restore completed", "backup", backupDir, "files", len(manifest.Files), "roots", len(manifest.Roots))
	return nil
}
