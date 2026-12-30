// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: task/worker/worker_test
// +----------------------------------------------------------------------
package worker_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/darkerjoe/lionrpa/engine"
	"github.com/darkerjoe/lionrpa/task"
	"github.com/darkerjoe/lionrpa/task/worker"
	"github.com/darkerjoe/lionrpa/workflow"
)

type testWorkflow struct {
	mu    sync.Mutex
	calls int
}

func (w *testWorkflow) Name() string        { return "test.workflow" }
func (w *testWorkflow) Version() string     { return "0.1.0" }
func (w *testWorkflow) Description() string { return "test task workflow" }
func (w *testWorkflow) Maturity() workflow.Maturity {
	return workflow.MaturityExperimental
}
func (w *testWorkflow) Risk() workflow.Risk { return workflow.Risk{Level: workflow.RiskLow} }
func (w *testWorkflow) InputSchema() json.RawMessage {
	return json.RawMessage(`{"type":"object"}`)
}
func (w *testWorkflow) Run(_ context.Context, _ workflow.Environment, raw json.RawMessage) (workflow.Result, error) {
	var input struct {
		Mode string `json:"mode"`
	}
	if err := json.Unmarshal(raw, &input); err != nil {
		return workflow.Result{}, err
	}
	w.mu.Lock()
	w.calls++
	call := w.calls
	w.mu.Unlock()
	switch input.Mode {
	case "success":
		return workflow.Result{Status: workflow.StatusSucceeded, Output: json.RawMessage(`{"done":true}`)}, nil
	case "needs_human":
		return workflow.Result{Status: workflow.StatusNeedsHuman}, nil
	case "retry":
		if call == 1 {
			return workflow.Result{Status: workflow.StatusRetryable}, nil
		}
		return workflow.Result{Status: workflow.StatusSucceeded, Output: json.RawMessage(`{"retried":true}`)}, nil
	case "failed":
		return workflow.Result{Status: workflow.StatusFailed}, nil
	case "error":
		return workflow.Result{}, errors.New("workflow error")
	default:
		return workflow.Result{Status: workflow.StatusFailed}, nil
	}
}

func newWorker(t *testing.T, maxAttempts int, mode string, backoff time.Duration) (*worker.Worker, *task.FileStore, *testWorkflow, task.Task) {
	t.Helper()
	store, err := task.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	wf := &testWorkflow{}
	eng, err := engine.New(engine.Options{Workflows: []workflow.Workflow{wf}})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	taskItem, err := store.Enqueue(context.Background(), task.NewTask{
		Workflow: "test.workflow", Input: []byte(`{"mode":"` + mode + `"}`), MaxAttempts: maxAttempts,
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	w, err := worker.New(worker.Options{
		Store: store, Engine: eng, WorkerID: "worker-test", RetryBackoff: backoff,
	})
	if err != nil {
		t.Fatalf("worker.New: %v", err)
	}
	return w, store, wf, taskItem
}

func TestWorkerSuccessNeedsHumanAndFailure(t *testing.T) {
	for _, tc := range []struct {
		mode   string
		status task.Status
	}{
		{"success", task.StatusSucceeded},
		{"needs_human", task.StatusNeedsHuman},
		{"failed", task.StatusFailed},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			w, store, _, item := newWorker(t, 1, tc.mode, time.Second)
			got, claimed, err := w.RunOnce(context.Background())
			if err != nil || !claimed {
				t.Fatalf("RunOnce = %+v, %v, %v", got, claimed, err)
			}
			updated, err := store.Get(context.Background(), item.ID)
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			if updated.Status != tc.status || updated.Attempts != 1 {
				t.Fatalf("task = %+v", updated)
			}
			if tc.mode == "success" {
				var output struct {
					Done bool `json:"done"`
				}
				if err := json.Unmarshal(updated.Output, &output); err != nil || !output.Done {
					t.Fatalf("output = %s, err=%v", updated.Output, err)
				}
			}
		})
	}
}

func TestWorkerRetriesThenSucceeds(t *testing.T) {
	w, store, wf, item := newWorker(t, 2, "retry", time.Millisecond)
	first, claimed, err := w.RunOnce(context.Background())
	if err != nil || !claimed {
		t.Fatalf("first RunOnce = %+v, %v, %v", first, claimed, err)
	}
	if first.Status != task.StatusPending || first.Attempts != 1 {
		t.Fatalf("first = %+v", first)
	}
	time.Sleep(2 * time.Millisecond)
	second, claimed, err := w.RunOnce(context.Background())
	if err != nil || !claimed {
		t.Fatalf("second RunOnce = %+v, %v, %v", second, claimed, err)
	}
	updated, err := store.Get(context.Background(), item.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if updated.Status != task.StatusSucceeded || updated.Attempts != 2 || wf.calls != 2 {
		t.Fatalf("task = %+v, calls=%d", updated, wf.calls)
	}
}

func TestWorkerRejectsInvalidOptions(t *testing.T) {
	store, err := task.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	eng, err := engine.New(engine.Options{Workflows: []workflow.Workflow{&testWorkflow{}}})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	if _, err := worker.New(worker.Options{}); !errors.Is(err, worker.ErrInvalidWorker) {
		t.Fatalf("empty options error = %v", err)
	}
	if _, err := worker.New(worker.Options{Store: store, Engine: eng}); !errors.Is(err, worker.ErrInvalidWorker) {
		t.Fatalf("missing worker ID error = %v", err)
	}
	if _, err := worker.New(worker.Options{Store: store, Engine: eng, WorkerID: "w", Lease: -1}); !errors.Is(err, worker.ErrInvalidWorker) {
		t.Fatalf("negative lease error = %v", err)
	}
}
