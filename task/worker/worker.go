// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: task/worker
// +----------------------------------------------------------------------
// Package worker claims durable tasks and executes them through the RPA engine.
package worker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/darkerjoe/lionrpa/engine"
	"github.com/darkerjoe/lionrpa/task"
	"github.com/darkerjoe/lionrpa/workflow"
)

// Options configures a Worker.
type Options struct {
	Store        task.Store
	Engine       *engine.Engine
	WorkerID     string
	Lease        time.Duration
	PollInterval time.Duration
	RetryBackoff time.Duration
	OnResult     func(task.Task)
}

// Worker executes queued tasks one at a time.
type Worker struct {
	store        task.Store
	engine       *engine.Engine
	workerID     string
	lease        time.Duration
	pollInterval time.Duration
	retryBackoff time.Duration
	onResult     func(task.Task)
}

// ErrInvalidWorker reports invalid Worker configuration.
var ErrInvalidWorker = errors.New("rpa: invalid task worker")

// New validates Worker options.
func New(opts Options) (*Worker, error) {
	if opts.Store == nil {
		return nil, fmt.Errorf("%w: task store is required", ErrInvalidWorker)
	}
	if opts.Engine == nil {
		return nil, fmt.Errorf("%w: engine is required", ErrInvalidWorker)
	}
	if opts.WorkerID == "" {
		return nil, fmt.Errorf("%w: worker ID is required", ErrInvalidWorker)
	}
	if opts.Lease < 0 || opts.PollInterval < 0 || opts.RetryBackoff < 0 {
		return nil, fmt.Errorf("%w: durations must not be negative", ErrInvalidWorker)
	}
	if opts.Lease == 0 {
		opts.Lease = 2 * time.Minute
	}
	if opts.PollInterval == 0 {
		opts.PollInterval = time.Second
	}
	if opts.RetryBackoff == 0 {
		opts.RetryBackoff = 30 * time.Second
	}
	return &Worker{
		store:        opts.Store,
		engine:       opts.Engine,
		workerID:     opts.WorkerID,
		lease:        opts.Lease,
		pollInterval: opts.PollInterval,
		retryBackoff: opts.RetryBackoff,
		onResult:     opts.OnResult,
	}, nil
}

// RunOnce claims and executes at most one task. The bool reports whether a task
// was claimed. Workflow failures are persisted on the task and are not returned
// as a top-level error when the state update succeeds.
func (w *Worker) RunOnce(ctx context.Context) (task.Task, bool, error) {
	if w == nil {
		return task.Task{}, false, ErrInvalidWorker
	}
	if ctx == nil {
		ctx = context.Background()
	}
	item, ok, err := w.store.Claim(ctx, w.workerID, w.lease)
	if err != nil || !ok {
		return task.Task{}, ok, err
	}

	result, runErr := w.engine.Run(ctx, item.Workflow, item.Input)
	now := time.Now().UTC()
	item.UpdatedAt = now
	item.LeaseOwner = ""
	item.LeaseUntil = time.Time{}

	switch {
	case runErr != nil && ctx.Err() != nil:
		// Do not burn the attempt on worker shutdown; make the task due again.
		item.Attempts--
		item.Status = task.StatusPending
		item.RunAfter = now
		item.Error = "interrupted"
		item.FinishedAt = nil
	case runErr != nil:
		w.retryOrFail(&item, now, runErr.Error())
	case result.Status == workflow.StatusSucceeded:
		item.Status = task.StatusSucceeded
		item.Output = append([]byte(nil), result.Output...)
		item.Error = ""
		item.FinishedAt = &now
	case result.Status == workflow.StatusNeedsHuman:
		item.Status = task.StatusNeedsHuman
		item.Error = "needs_human"
		item.FinishedAt = &now
	case result.Status == workflow.StatusRetryable:
		w.retryOrFail(&item, now, "workflow requested retry")
	case result.Status == workflow.StatusCancelled:
		item.Status = task.StatusCancelled
		item.Error = "cancelled"
		item.FinishedAt = &now
	default:
		item.Status = task.StatusFailed
		item.Error = fmt.Sprintf("workflow status %q", result.Status)
		item.FinishedAt = &now
	}

	updated, err := w.store.Update(ctx, item)
	if err != nil {
		return task.Task{}, true, err
	}
	if w.onResult != nil {
		w.onResult(updated)
	}
	if ctx.Err() != nil && runErr != nil {
		return updated, true, ctx.Err()
	}
	return updated, true, nil
}

func (w *Worker) retryOrFail(item *task.Task, now time.Time, message string) {
	item.Error = message
	item.FinishedAt = nil
	if item.Attempts < item.MaxAttempts {
		item.Status = task.StatusPending
		item.RunAfter = now.Add(w.retryBackoff)
		return
	}
	item.Status = task.StatusFailed
	item.FinishedAt = &now
}

// Run polls the queue until ctx is canceled or a queue/update error occurs.
func (w *Worker) Run(ctx context.Context) error {
	if w == nil {
		return ErrInvalidWorker
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, claimed, err := w.RunOnce(ctx)
		if err != nil {
			return err
		}
		if claimed {
			continue
		}
		timer := time.NewTimer(w.pollInterval)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return ctx.Err()
		case <-timer.C:
		}
	}
}
