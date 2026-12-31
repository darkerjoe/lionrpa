// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: cmd/lionrpa-status
// +----------------------------------------------------------------------
// Command lionrpa-status prints a read-only operational snapshot of the
// account, task and canonical dataset stores.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/darkerjoe/lionrpa/account"
	coreconfig "github.com/darkerjoe/lionrpa/config"
	"github.com/darkerjoe/lionrpa/dataset"
	"github.com/darkerjoe/lionrpa/ops/status"
	"github.com/darkerjoe/lionrpa/task"
)

func main() {
	rpaConfigPath := flag.String("rpa-config", "", "path to RPA runtime JSON config")
	flag.Parse()
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)
	if err := run(*rpaConfigPath, logger); err != nil {
		logger.Error("status failed", "error", err)
		os.Exit(1)
	}
}

func run(rpaConfigPath string, logger *slog.Logger) error {
	if strings.TrimSpace(rpaConfigPath) == "" {
		return errors.New("-rpa-config is required")
	}
	cfg, err := coreconfig.LoadFile(rpaConfigPath)
	if err != nil {
		return err
	}
	accountStore, err := account.NewFileStore(cfg.Account.StoreRoot)
	if err != nil {
		return fmt.Errorf("open account store: %w", err)
	}
	defer func() { _ = accountStore.Close() }()
	var taskStore task.Store
	if strings.TrimSpace(cfg.Tasks.StoreRoot) != "" {
		store, err := task.NewFileStore(cfg.Tasks.StoreRoot)
		if err != nil {
			return fmt.Errorf("open task store: %w", err)
		}
		defer func() { _ = store.Close() }()
		taskStore = store
	}
	var datasetStore *dataset.FileStore
	if strings.TrimSpace(cfg.Datasets.StoreRoot) != "" {
		store, err := dataset.OpenFileStore(cfg.Datasets.StoreRoot, nil)
		if err != nil {
			return fmt.Errorf("open dataset store: %w", err)
		}
		datasetStore = store
	}
	report, err := status.Build(context.Background(), status.Options{
		Accounts: accountStore, Tasks: taskStore, Datasets: datasetStore,
	})
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return fmt.Errorf("encode status: %w", err)
	}
	logger.Debug("status completed")
	return nil
}
