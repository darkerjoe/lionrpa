// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: cmd/lionrpa-media-archive
// +----------------------------------------------------------------------
// Command lionrpa-media-archive archives media URLs referenced by canonical
// datasets into the dataset store's .media directory.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	coreconfig "github.com/darkerjoe/lionrpa/config"
	"github.com/darkerjoe/lionrpa/ops/mediaarchive"
)

func main() {
	rpaConfigPath := flag.String("rpa-config", "", "path to RPA runtime JSON config")
	datasets := flag.String("datasets", "", "comma-separated canonical dataset names (default: all)")
	dryRun := flag.Bool("dry-run", false, "plan only; do not download or write manifest")
	refresh := flag.Bool("refresh", false, "re-download URLs already present in the manifest")
	limit := flag.Int("limit", 0, "maximum unique URLs to process (0 = all)")
	maxBytes := flag.Int64("max-bytes", mediaarchive.DefaultMaxBytes, "maximum bytes per media file")
	timeout := flag.Duration("timeout", mediaarchive.DefaultRequestTimeout, "per-request timeout")
	allowPrivate := flag.Bool("allow-private", false, "allow private/loopback media addresses (testing only)")
	prune := flag.Bool("prune", false, "remove manifest entries and object files no longer referenced by the full canonical store")
	flag.Parse()
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)
	if err := run(*rpaConfigPath, *datasets, *dryRun, *refresh, *limit, *maxBytes, *timeout, *allowPrivate, *prune, logger); err != nil {
		logger.Error("media archive failed", "error", err)
		os.Exit(1)
	}
}

func run(rpaConfigPath, datasets string, dryRun, refresh bool, limit int, maxBytes int64, timeout time.Duration, allowPrivate, prune bool, logger *slog.Logger) error {
	if strings.TrimSpace(rpaConfigPath) == "" {
		return fmt.Errorf("-rpa-config is required")
	}
	cfg, err := coreconfig.LoadFile(rpaConfigPath)
	if err != nil {
		return err
	}
	if strings.TrimSpace(cfg.Datasets.StoreRoot) == "" {
		return fmt.Errorf("rpa config datasets.store_root is required")
	}
	report, err := mediaarchive.Run(context.Background(), mediaarchive.Options{
		StoreRoot:      cfg.Datasets.StoreRoot,
		Datasets:       splitDatasets(datasets),
		DryRun:         dryRun,
		Refresh:        refresh,
		Limit:          limit,
		MaxBytes:       maxBytes,
		RequestTimeout: timeout,
		AllowPrivate:   allowPrivate,
		Prune:          prune,
	})
	if err != nil {
		return err
	}
	logger.Info("media archive completed",
		"scanned_datasets", report.ScannedDatasets,
		"scanned_items", report.ScannedItems,
		"media_references", report.MediaReferences,
		"unique_urls", report.UniqueURLs,
		"archived", report.Archived,
		"reused", report.Reused,
		"would_archive", report.WouldArchive,
		"would_reuse", report.WouldReuse,
		"skipped", report.Skipped,
		"failed", report.Failed,
		"bytes", report.Bytes,
		"pruned_entries", report.PrunedEntries,
		"pruned_files", report.PrunedFiles,
		"would_prune_entries", report.WouldPruneEntries,
		"would_prune_files", report.WouldPruneFiles,
		"dry_run", report.DryRun,
	)
	for _, message := range report.Errors {
		logger.Error("media archive item failed", "detail", message)
	}
	if report.Failed > 0 {
		return fmt.Errorf("%d media URLs failed", report.Failed)
	}
	return nil
}

func splitDatasets(raw string) []string {
	parts := strings.Split(raw, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if value := strings.TrimSpace(part); value != "" {
			result = append(result, value)
		}
	}
	return result
}
