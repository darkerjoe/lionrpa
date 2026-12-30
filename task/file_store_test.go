// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: task/file_store_test
// +----------------------------------------------------------------------
package task_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/darkerjoe/lionrpa/task"
)

func TestFileStoreLifecycleAndClaim(t *testing.T) {
	store, err := task.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	first, err := store.Enqueue(ctx, task.NewTask{Workflow: "test.workflow", Input: []byte(`{"x":1}`)})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if first.Status != task.StatusPending || first.MaxAttempts != 1 || first.Attempts != 0 {
		t.Fatalf("task = %+v", first)
	}
	if got, err := store.Get(ctx, first.ID); err != nil || got.Workflow != "test.workflow" {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	list, err := store.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("List = %+v, %v", list, err)
	}

	claimed, ok, err := store.Claim(ctx, "worker-1", time.Minute)
	if err != nil || !ok || claimed.ID != first.ID {
		t.Fatalf("Claim = %+v, %v, %v", claimed, ok, err)
	}
	if claimed.Status != task.StatusRunning || claimed.Attempts != 1 || claimed.LeaseOwner != "worker-1" || claimed.LeaseUntil.IsZero() {
		t.Fatalf("claimed = %+v", claimed)
	}
	if _, ok, err := store.Claim(ctx, "worker-2", time.Minute); err != nil || ok {
		t.Fatalf("second Claim = %v, %v", ok, err)
	}

	claimed.Status = task.StatusSucceeded
	claimed.Output = []byte(`{"ok":true}`)
	claimed.LeaseOwner = ""
	claimed.LeaseUntil = time.Time{}
	updated, err := store.Update(ctx, claimed)
	if err != nil || updated.Status != task.StatusSucceeded || string(updated.Output) != `{"ok":true}` {
		t.Fatalf("Update = %+v, %v", updated, err)
	}
}

func TestFileStoreCancelAndConcurrentClaim(t *testing.T) {
	root := t.TempDir()
	store, err := task.NewFileStore(root)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	item, err := store.Enqueue(ctx, task.NewTask{Workflow: "test.workflow"})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	cancelled, err := store.Cancel(ctx, item.ID)
	if err != nil || cancelled.Status != task.StatusCancelled || cancelled.FinishedAt == nil {
		t.Fatalf("Cancel = %+v, %v", cancelled, err)
	}
	if _, err := store.Cancel(ctx, item.ID); !errors.Is(err, task.ErrNotCancellable) {
		t.Fatalf("second Cancel error = %v", err)
	}

	other, err := task.NewFileStore(root)
	if err != nil {
		t.Fatalf("second NewFileStore: %v", err)
	}
	defer other.Close()
	if _, err := store.Enqueue(ctx, task.NewTask{Workflow: "test.workflow"}); err != nil {
		t.Fatalf("Enqueue claim task: %v", err)
	}
	type outcome struct {
		ok  bool
		err error
	}
	start := make(chan struct{})
	results := make(chan outcome, 2)
	for _, candidate := range []*task.FileStore{store, other} {
		go func(candidate *task.FileStore) {
			<-start
			_, ok, err := candidate.Claim(ctx, "worker", time.Minute)
			results <- outcome{ok: ok, err: err}
		}(candidate)
	}
	close(start)
	claimed := 0
	for i := 0; i < 2; i++ {
		got := <-results
		if got.err != nil {
			t.Fatalf("Claim error: %v", got.err)
		}
		if got.ok {
			claimed++
		}
	}
	if claimed != 1 {
		t.Fatalf("claimed %d tasks, want 1", claimed)
	}
}

func TestFileStorePriorityAndResume(t *testing.T) {
	store, err := task.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	low, err := store.Enqueue(ctx, task.NewTask{Workflow: "test.low", Priority: 1})
	if err != nil {
		t.Fatalf("Enqueue low: %v", err)
	}
	high, err := store.Enqueue(ctx, task.NewTask{Workflow: "test.high", Priority: 10})
	if err != nil {
		t.Fatalf("Enqueue high: %v", err)
	}
	claimed, ok, err := store.Claim(ctx, "worker", time.Minute)
	if err != nil || !ok || claimed.ID != high.ID {
		t.Fatalf("priority Claim = %+v, %v, %v", claimed, ok, err)
	}
	claimed.Status = task.StatusNeedsHuman
	if _, err := store.Update(ctx, claimed); err != nil {
		t.Fatalf("Update needs_human: %v", err)
	}
	resumed, err := store.Resume(ctx, high.ID)
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if resumed.Status != task.StatusPending || resumed.Attempts != 0 || resumed.Error != "" {
		t.Fatalf("resumed = %+v", resumed)
	}
	if _, err := store.Resume(ctx, low.ID); !errors.Is(err, task.ErrNotResumable) {
		t.Fatalf("Resume low error = %v", err)
	}
	events := resumed.Events
	if len(events) < 4 || events[len(events)-1].Type != "resumed" || events[len(events)-2].Type != string(task.StatusNeedsHuman) {
		t.Fatalf("events = %+v", events)
	}
}

func TestFileStoreReclaimsExpiredLeaseAndRejectsInvalidTasks(t *testing.T) {
	store, err := task.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	first, err := store.Enqueue(ctx, task.NewTask{Workflow: "test.workflow"})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if _, ok, err := store.Claim(ctx, "worker-1", time.Millisecond); err != nil || !ok {
		t.Fatalf("first Claim = %v, %v", ok, err)
	}
	time.Sleep(5 * time.Millisecond)
	claimed, ok, err := store.Claim(ctx, "worker-2", time.Minute)
	if err != nil || !ok || claimed.ID != first.ID || claimed.Attempts != 2 {
		t.Fatalf("reclaim = %+v, %v, %v", claimed, ok, err)
	}

	future, err := store.Enqueue(ctx, task.NewTask{Workflow: "test.workflow", RunAfter: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatalf("future Enqueue: %v", err)
	}
	if _, ok, err := store.Claim(ctx, "worker-3", time.Minute); err != nil || ok {
		t.Fatalf("claim running/future = %v, %v", ok, err)
	}
	if got, err := store.Get(ctx, future.ID); err != nil || got.Status != task.StatusPending {
		t.Fatalf("future task = %+v, %v", got, err)
	}

	invalid := []task.NewTask{
		{},
		{Workflow: "test", Input: []byte(`{`)},
		{Workflow: "test", MaxAttempts: -1},
	}
	for _, item := range invalid {
		if _, err := store.Enqueue(ctx, item); !errors.Is(err, task.ErrInvalid) {
			t.Fatalf("Enqueue(%+v) error = %v", item, err)
		}
	}
	if _, err := store.Get(ctx, "bad"); !errors.Is(err, task.ErrInvalid) {
		t.Fatalf("Get invalid error = %v", err)
	}
	if _, err := store.Get(ctx, "task-"+"00000000000000000000000000000000"); !errors.Is(err, task.ErrNotFound) {
		t.Fatalf("Get unknown error = %v", err)
	}
	if _, _, err := store.Claim(ctx, "", time.Minute); !errors.Is(err, task.ErrInvalid) {
		t.Fatalf("Claim invalid owner error = %v", err)
	}
}
