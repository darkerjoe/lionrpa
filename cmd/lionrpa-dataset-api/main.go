// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: cmd/lionrpa-dataset-api
// +----------------------------------------------------------------------
// Command lionrpa-dataset-api serves canonical collection datasets.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	coreconfig "github.com/darkerjoe/lionrpa/config"
	"github.com/darkerjoe/lionrpa/dataset"
	"github.com/darkerjoe/lionrpa/datasetapi"
)

func main() {
	rpaConfigPath := flag.String("rpa-config", "", "path to RPA runtime JSON config")
	flag.Parse()
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)
	if err := run(*rpaConfigPath, logger); err != nil {
		logger.Error("dataset api failed", "error", err)
		os.Exit(1)
	}
}

func run(rpaConfigPath string, logger *slog.Logger) error {
	if rpaConfigPath == "" {
		return errors.New("-rpa-config is required")
	}
	cfg, err := coreconfig.LoadFile(rpaConfigPath)
	if err != nil {
		return err
	}
	if strings.TrimSpace(cfg.Datasets.StoreRoot) == "" {
		return errors.New("rpa config datasets.store_root is required")
	}
	if strings.TrimSpace(cfg.API.DatasetListen) == "" {
		return errors.New("rpa config api.dataset_listen is required")
	}
	consumers, err := loadConsumers(cfg)
	if err != nil {
		return err
	}
	store, err := dataset.OpenFileStore(cfg.Datasets.StoreRoot, nil)
	if err != nil {
		return err
	}
	apiServer, err := datasetapi.New(datasetapi.Options{
		Store:              store,
		Consumers:          consumers,
		Logger:             logger,
		AuditPath:          cfg.API.AuditPath,
		RateLimitPerMinute: cfg.API.RateLimitPerMinute,
		TrustedProxies:     cfg.API.TrustedProxies,
		MediaRoot:          filepath.Join(cfg.Datasets.StoreRoot, ".media"),
	})
	if err != nil {
		return err
	}
	defer func() { _ = apiServer.Close() }()
	listener, err := net.Listen("tcp", cfg.API.DatasetListen)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.API.DatasetListen, err)
	}
	server := &http.Server{
		Handler:           apiServer.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(listener) }()
	logger.Info("lionrpa dataset api listening", "address", listener.Addr().String())
	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}

func loadConsumers(cfg coreconfig.File) ([]datasetapi.ConsumerCredential, error) {
	if len(cfg.API.Consumers) > 0 {
		consumers := make([]datasetapi.ConsumerCredential, 0, len(cfg.API.Consumers))
		for _, configured := range cfg.API.Consumers {
			for _, envName := range configured.TokenEnvNames() {
				value := strings.TrimSpace(os.Getenv(envName))
				if value == "" {
					return nil, fmt.Errorf("environment variable %s for api consumer %s is required", envName, configured.ID)
				}
				consumers = append(consumers, datasetapi.ConsumerCredential{ID: configured.ID, Token: value})
			}
		}
		return consumers, nil
	}
	if strings.TrimSpace(cfg.API.ConsumerID) == "" {
		return nil, errors.New("rpa config api.consumer_id is required when api.consumers is not configured")
	}
	token := strings.TrimSpace(os.Getenv("RPA_API_TOKEN"))
	if token == "" {
		return nil, errors.New("RPA_API_TOKEN environment variable is required")
	}
	return []datasetapi.ConsumerCredential{{ID: cfg.API.ConsumerID, Token: token}}, nil
}
