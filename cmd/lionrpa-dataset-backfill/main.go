// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: cmd/lionrpa-dataset-backfill
// +----------------------------------------------------------------------
// Command lionrpa-dataset-backfill replays completed task outputs into the
// canonical dataset store.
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
	"github.com/darkerjoe/lionrpa/dataset"
	"github.com/darkerjoe/lionrpa/dataset/backfill"
	"github.com/darkerjoe/lionrpa/task"
)

func main() {
	rpaConfigPath := flag.String("rpa-config", "", "path to RPA runtime JSON config")
	workflow := flag.String("workflow", "", "only replay one workflow")
	limit := flag.Int("limit", 0, "maximum eligible tasks to process (0 = all)")
	dryRun := flag.Bool("dry-run", false, "project only; do not write canonical store")
	flag.Parse()
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)
	if err := run(*rpaConfigPath, *workflow, *limit, *dryRun, logger); err != nil {
		logger.Error("dataset backfill failed", "error", err)
		os.Exit(1)
	}
}

func run(rpaConfigPath, workflow string, limit int, dryRun bool, logger *slog.Logger) error {
	if strings.TrimSpace(rpaConfigPath) == "" {
		return errors.New("-rpa-config is required")
	}
	cfg, err := coreconfig.LoadFile(rpaConfigPath)
	if err != nil {
		return err
	}
	if strings.TrimSpace(cfg.Tasks.StoreRoot) == "" {
		return errors.New("rpa config tasks.store_root is required")
	}
	if strings.TrimSpace(cfg.Datasets.StoreRoot) == "" {
		return errors.New("rpa config datasets.store_root is required")
	}
	taskStore, err := task.NewFileStore(cfg.Tasks.StoreRoot)
	if err != nil {
		return fmt.Errorf("open task store: %w", err)
	}
	defer func() { _ = taskStore.Close() }()
	datasetStore, err := dataset.OpenFileStore(cfg.Datasets.StoreRoot, nil)
	if err != nil {
		return fmt.Errorf("open dataset store: %w", err)
	}
	report, err := backfill.Run(context.Background(), backfill.Options{
		Tasks: taskStore, Store: datasetStore, Workflow: workflow, Limit: limit, DryRun: dryRun,
	})
	if err != nil {
		return err
	}
	logger.Info("dataset backfill completed",
		"scanned", report.Scanned,
		"matched", report.Matched,
		"ingested", report.Ingested,
		"dry_run", report.DryRun,
		"unsupported", report.Unsupported,
		"skipped", report.Skipped,
		"failed", report.Failed,
	)
	for _, message := range report.Errors {
		logger.Error("dataset backfill task failed", "detail", message)
	}
	if report.Failed > 0 {
		return fmt.Errorf("%d task(s) failed", report.Failed)
	}
	return nil
}
