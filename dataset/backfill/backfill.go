// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/backfill
// +----------------------------------------------------------------------
// Package backfill replays completed task outputs into the canonical
// dataset store. It is used for historical data and recovery when a worker
// finished a task but failed to ingest its result.
package backfill

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/darkerjoe/lionrpa/dataset"
	"github.com/darkerjoe/lionrpa/task"
)

// Options configures one backfill pass.
type Options struct {
	Tasks    task.Store
	Store    *dataset.FileStore
	Workflow string
	Limit    int
	DryRun   bool
}

// Report summarizes one backfill pass.
type Report struct {
	Scanned     int      `json:"scanned"`
	Matched     int      `json:"matched"`
	Ingested    int      `json:"ingested"`
	DryRun      int      `json:"dry_run"`
	Unsupported int      `json:"unsupported"`
	Skipped     int      `json:"skipped"`
	Failed      int      `json:"failed"`
	Errors      []string `json:"errors,omitempty"`
}

// Run replays succeeded tasks in creation order. Individual task failures are
// collected in Report.Errors and do not stop the pass.
func Run(ctx context.Context, opts Options) (Report, error) {
	if opts.Tasks == nil {
		return Report{}, errors.New("backfill: task store is required")
	}
	if opts.Store == nil {
		return Report{}, errors.New("backfill: dataset store is required")
	}
	if opts.Limit < 0 {
		return Report{}, errors.New("backfill: limit must not be negative")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	tasks, err := opts.Tasks.List(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("backfill: list tasks: %w", err)
	}
	report := Report{Scanned: len(tasks)}
	processed := 0
	for _, item := range tasks {
		if item.Status != task.StatusSucceeded || len(item.Output) == 0 {
			report.Skipped++
			continue
		}
		if workflow := strings.TrimSpace(opts.Workflow); workflow != "" && item.Workflow != workflow {
			report.Skipped++
			continue
		}
		if opts.Limit > 0 && processed >= opts.Limit {
			break
		}
		processed++
		report.Matched++
		envelope, err := dataset.ProjectWorkflow(item.Workflow, item.Input, item.Output)
		if errors.Is(err, dataset.ErrUnsupportedWorkflow) {
			report.Unsupported++
			continue
		}
		if err != nil {
			report.Failed++
			report.Errors = append(report.Errors, fmt.Sprintf("%s: %v", item.ID, err))
			continue
		}
		if opts.DryRun {
			report.DryRun++
			continue
		}
		if err := opts.Store.Upsert(ctx, envelope); err != nil {
			report.Failed++
			report.Errors = append(report.Errors, fmt.Sprintf("%s: %v", item.ID, err))
			continue
		}
		report.Ingested++
	}
	return report, nil
}
