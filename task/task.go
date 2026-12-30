// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: task/task
// +----------------------------------------------------------------------
// Package task defines durable workflow tasks and their file-backed queue.
package task

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Status is the lifecycle state of a task.
type Status string

const (
	// StatusPending means the task is ready to be claimed when RunAfter is due.
	StatusPending Status = "pending"
	// StatusRunning means a worker holds a lease.
	StatusRunning Status = "running"
	// StatusSucceeded means the task completed successfully.
	StatusSucceeded Status = "succeeded"
	// StatusFailed means the task reached a terminal failure.
	StatusFailed Status = "failed"
	// StatusNeedsHuman means the workflow requested human intervention.
	StatusNeedsHuman Status = "needs_human"
	// StatusCancelled means the task was cancelled.
	StatusCancelled Status = "cancelled"
)

// Event is one durable task lifecycle record.
type Event struct {
	At       time.Time `json:"at"`
	Type     string    `json:"type"`
	Status   Status    `json:"status"`
	Attempts int       `json:"attempts"`
	Message  string    `json:"message,omitempty"`
}

// Task is one durable workflow invocation.
type Task struct {
	ID          string          `json:"id"`
	ConsumerID  string          `json:"consumer_id,omitempty"`
	Workflow    string          `json:"workflow"`
	Input       json.RawMessage `json:"input,omitempty"`
	Priority    int             `json:"priority,omitempty"`
	Status      Status          `json:"status"`
	Attempts    int             `json:"attempts"`
	MaxAttempts int             `json:"max_attempts"`
	RunAfter    time.Time       `json:"run_after,omitempty"`
	LeaseOwner  string          `json:"lease_owner,omitempty"`
	LeaseUntil  time.Time       `json:"lease_until,omitempty"`
	Output      json.RawMessage `json:"output,omitempty"`
	Error       string          `json:"error,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	StartedAt   *time.Time      `json:"started_at,omitempty"`
	FinishedAt  *time.Time      `json:"finished_at,omitempty"`
	Events      []Event         `json:"events,omitempty"`
}

// NewTask describes a task to enqueue.
type NewTask struct {
	ConsumerID  string
	Workflow    string
	Input       json.RawMessage
	Priority    int
	MaxAttempts int
	RunAfter    time.Time
}

// Store is the durable task queue contract. Implementations must be safe for
// concurrent use within one process.
type Store interface {
	Enqueue(ctx context.Context, input NewTask) (Task, error)
	Get(ctx context.Context, id string) (Task, error)
	List(ctx context.Context) ([]Task, error)
	Claim(ctx context.Context, owner string, lease time.Duration) (Task, bool, error)
	Update(ctx context.Context, task Task) (Task, error)
	Cancel(ctx context.Context, id string) (Task, error)
	Resume(ctx context.Context, id string) (Task, error)
}

var (
	// ErrNotFound reports an unknown task ID.
	ErrNotFound = errors.New("rpa: task not found")
	// ErrInvalid reports invalid task data.
	ErrInvalid = errors.New("rpa: invalid task")
	// ErrNotCancellable reports that a task is already running or terminal.
	ErrNotCancellable = errors.New("rpa: task is not cancellable")
	// ErrNotResumable reports that a task is not waiting for human input.
	ErrNotResumable = errors.New("rpa: task is not resumable")
)
