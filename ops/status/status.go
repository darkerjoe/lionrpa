// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: ops/status
// +----------------------------------------------------------------------
// Package status builds a read-only operational snapshot from the account,
// task and canonical dataset stores.
package status

import (
	"context"
	"fmt"
	"time"

	"github.com/darkerjoe/lionrpa/account"
	"github.com/darkerjoe/lionrpa/dataset"
	"github.com/darkerjoe/lionrpa/task"
)

// Report is the operational snapshot returned by the status command.
type Report struct {
	GeneratedAt time.Time        `json:"generated_at"`
	Tasks       TaskSummary      `json:"tasks"`
	Accounts    AccountSummary   `json:"accounts"`
	Datasets    []DatasetSummary `json:"datasets"`
	Warnings    []string         `json:"warnings,omitempty"`
}

// TaskSummary summarizes durable queue state.
type TaskSummary struct {
	Total              int        `json:"total"`
	Pending            int        `json:"pending"`
	Running            int        `json:"running"`
	Succeeded          int        `json:"succeeded"`
	Failed             int        `json:"failed"`
	NeedsHuman         int        `json:"needs_human"`
	Cancelled          int        `json:"cancelled"`
	ExpiredLeases      int        `json:"expired_leases"`
	OldestPendingAt    *time.Time `json:"oldest_pending_at,omitempty"`
	OldestNeedsHumanAt *time.Time `json:"oldest_needs_human_at,omitempty"`
}

// AccountSummary summarizes registered execution accounts.
type AccountSummary struct {
	Total                  int        `json:"total"`
	Active                 int        `json:"active"`
	PendingLogin           int        `json:"pending_login"`
	ReauthRequired         int        `json:"reauth_required"`
	Disabled               int        `json:"disabled"`
	OldestReauthRequiredAt *time.Time `json:"oldest_reauth_required_at,omitempty"`
}

// DatasetSummary summarizes canonical dataset coverage.
type DatasetSummary struct {
	Dataset       string   `json:"dataset"`
	SchemaVersion string   `json:"schema_version"`
	Returned      int      `json:"returned"`
	Total         *int     `json:"total"`
	Complete      bool     `json:"complete"`
	Truncated     bool     `json:"truncated"`
	MissingFields []string `json:"missing_fields,omitempty"`
}

// Options selects the stores to inspect.
type Options struct {
	Accounts account.Store
	Tasks    task.Store
	Datasets *dataset.FileStore
	Now      func() time.Time
}

// Build reads all configured stores and returns the current snapshot.
func Build(ctx context.Context, opts Options) (Report, error) {
	now := time.Now().UTC
	if opts.Now != nil {
		now = opts.Now
	}
	report := Report{GeneratedAt: now().UTC(), Datasets: []DatasetSummary{}}

	if opts.Tasks != nil {
		tasks, err := opts.Tasks.List(ctx)
		if err != nil {
			return Report{}, fmt.Errorf("status: list tasks: %w", err)
		}
		report.Tasks.Total = len(tasks)
		for _, item := range tasks {
			switch item.Status {
			case task.StatusPending:
				report.Tasks.Pending++
				report.Tasks.OldestPendingAt = oldest(report.Tasks.OldestPendingAt, item.CreatedAt)
			case task.StatusRunning:
				report.Tasks.Running++
				if !item.LeaseUntil.IsZero() && item.LeaseUntil.Before(now()) {
					report.Tasks.ExpiredLeases++
				}
			case task.StatusSucceeded:
				report.Tasks.Succeeded++
			case task.StatusFailed:
				report.Tasks.Failed++
			case task.StatusNeedsHuman:
				report.Tasks.NeedsHuman++
				report.Tasks.OldestNeedsHumanAt = oldest(report.Tasks.OldestNeedsHumanAt, item.UpdatedAt)
			case task.StatusCancelled:
				report.Tasks.Cancelled++
			}
		}
	} else {
		report.Warnings = append(report.Warnings, "tasks.store_root is not configured")
	}

	if opts.Accounts != nil {
		accounts, err := opts.Accounts.List(ctx)
		if err != nil {
			return Report{}, fmt.Errorf("status: list accounts: %w", err)
		}
		report.Accounts.Total = len(accounts)
		for _, item := range accounts {
			switch item.Status {
			case account.StatusActive:
				report.Accounts.Active++
			case account.StatusPendingLogin:
				report.Accounts.PendingLogin++
			case account.StatusReauthRequired:
				report.Accounts.ReauthRequired++
				report.Accounts.OldestReauthRequiredAt = oldest(report.Accounts.OldestReauthRequiredAt, item.UpdatedAt)
			case account.StatusDisabled:
				report.Accounts.Disabled++
			}
		}
	} else {
		report.Warnings = append(report.Warnings, "account.store_root is not configured")
	}

	if opts.Datasets != nil {
		for _, name := range opts.Datasets.Names() {
			ds, err := opts.Datasets.List(ctx, name, 0, 0)
			if err != nil {
				return Report{}, fmt.Errorf("status: list dataset %s: %w", name, err)
			}
			report.Datasets = append(report.Datasets, DatasetSummary{
				Dataset:       ds.Name,
				SchemaVersion: ds.SchemaVersion,
				Returned:      ds.Coverage.Returned,
				Total:         ds.Coverage.Total,
				Complete:      ds.Coverage.Complete,
				Truncated:     ds.Coverage.Truncated,
				MissingFields: ds.Coverage.MissingFields,
			})
		}
	} else {
		report.Warnings = append(report.Warnings, "datasets.store_root is not configured")
	}
	return report, nil
}

func oldest(current *time.Time, candidate time.Time) *time.Time {
	if candidate.IsZero() {
		return current
	}
	if current == nil || candidate.Before(*current) {
		value := candidate
		return &value
	}
	return current
}
