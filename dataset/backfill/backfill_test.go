// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/backfill/backfill_test
// +----------------------------------------------------------------------
package backfill

import (
	"context"
	"testing"

	"github.com/darkerjoe/lionrpa/dataset"
	"github.com/darkerjoe/lionrpa/task"
)

const searchOutput = `{
  "captured_at":"2026-12-31T12:00:00Z","source_url":"https://www.xiaohongshu.com/search_result?keyword=x",
  "truncated":false,"items":[{"platform_id":"note-1","title":"标题","author":"作者","author_id":"u1",
  "likes":"1","media_type":"video","cover_url":"https://example.test/cover","url":"https://www.xiaohongshu.com/explore/note-1"}]
}`

func TestRunBackfill(t *testing.T) {
	ctx := context.Background()
	tasks, err := task.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tasks.Close() }()
	store, err := dataset.OpenFileStore(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	makeTask := func(workflow, output string, status task.Status) task.Task {
		created, err := tasks.Enqueue(ctx, task.NewTask{
			Workflow: workflow, Input: []byte(`{"account_id":"acc-1"}`), MaxAttempts: 1,
		})
		if err != nil {
			t.Fatal(err)
		}
		created.Status = status
		created.Output = []byte(output)
		updated, err := tasks.Update(ctx, created)
		if err != nil {
			t.Fatal(err)
		}
		return updated
	}
	search := makeTask("xiaohongshu.notes.search", searchOutput, task.StatusSucceeded)
	makeTask("xiaohongshu.notes.publish", `{"note_id":"x"}`, task.StatusSucceeded)
	makeTask("xiaohongshu.notes.search", searchOutput, task.StatusFailed)

	dry, err := Run(ctx, Options{Tasks: tasks, Store: store, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if dry.Scanned != 3 || dry.Matched != 2 || dry.DryRun != 1 || dry.Unsupported != 1 || dry.Skipped != 1 || dry.Failed != 0 {
		t.Fatalf("dry report = %#v", dry)
	}
	if _, err := store.Get(ctx, dataset.DatasetXiaohongshuNote,
		dataset.CanonicalID("xiaohongshu", "note", "note-1")); err == nil {
		t.Fatal("dry-run wrote canonical store")
	}

	report, err := Run(ctx, Options{Tasks: tasks, Store: store})
	if err != nil {
		t.Fatal(err)
	}
	if report.Ingested != 1 || report.Unsupported != 1 || report.Skipped != 1 || report.Failed != 0 {
		t.Fatalf("report = %#v", report)
	}
	item, err := store.Get(ctx, dataset.DatasetXiaohongshuNote,
		dataset.CanonicalID("xiaohongshu", "note", "note-1"))
	if err != nil {
		t.Fatal(err)
	}
	if item["platform_id"] != "note-1" {
		t.Fatalf("item = %#v", item)
	}

	filtered, err := Run(ctx, Options{Tasks: tasks, Store: store, Workflow: "xiaohongshu.notes.search", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Matched != 1 || filtered.DryRun != 1 || filtered.Unsupported != 0 || filtered.Skipped != 2 {
		t.Fatalf("filtered report = %#v", filtered)
	}
	_ = search
}
