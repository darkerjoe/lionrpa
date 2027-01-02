// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: ops/status/status_test
// +----------------------------------------------------------------------
package status

import (
	"context"
	"testing"
	"time"

	"github.com/darkerjoe/lionrpa/account"
	"github.com/darkerjoe/lionrpa/dataset"
	"github.com/darkerjoe/lionrpa/task"
)

func TestBuildOperationalSnapshot(t *testing.T) {
	ctx := context.Background()
	accountStore, err := account.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = accountStore.Close() }()
	active, err := accountStore.Create(ctx, account.CreateInput{ConsumerID: "c", Platform: "wechat", Product: "videos", Label: "active"})
	if err != nil {
		t.Fatal(err)
	}
	active.Status = account.StatusActive
	if _, err := accountStore.Update(ctx, active); err != nil {
		t.Fatal(err)
	}
	reauth, err := accountStore.Create(ctx, account.CreateInput{ConsumerID: "c", Platform: "wechat", Product: "store-shop", Label: "reauth"})
	if err != nil {
		t.Fatal(err)
	}
	reauth.Status = account.StatusReauthRequired
	if _, err := accountStore.Update(ctx, reauth); err != nil {
		t.Fatal(err)
	}

	tasks, err := task.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tasks.Close() }()
	pending, err := tasks.Enqueue(ctx, task.NewTask{Workflow: "wechat.videos.crawl", MaxAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	running, err := tasks.Enqueue(ctx, task.NewTask{Workflow: "wechat.videos.crawl", MaxAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	running.Status = task.StatusRunning
	running.Attempts = 1
	running.LeaseUntil = time.Now().Add(-time.Minute)
	if _, err := tasks.Update(ctx, running); err != nil {
		t.Fatal(err)
	}
	needsHuman, err := tasks.Enqueue(ctx, task.NewTask{Workflow: "xiaohongshu.notes.detail", MaxAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	needsHuman.Status = task.StatusNeedsHuman
	if _, err := tasks.Update(ctx, needsHuman); err != nil {
		t.Fatal(err)
	}
	_ = pending

	datasets, err := dataset.OpenFileStore(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := dataset.ProjectWorkflow("xiaohongshu.notes.search", []byte(`{"account_id":"acc-1"}`), []byte(`{
	  "captured_at":"2026-12-31T12:00:00Z","source_url":"https://www.xiaohongshu.com/search_result?keyword=x",
	  "truncated":true,"items":[{"platform_id":"note-1","title":"标题","author":"作者","author_id":"u1",
	  "likes":"1","media_type":"video","cover_url":"https://example.test/cover","url":"https://www.xiaohongshu.com/explore/note-1"}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := datasets.Upsert(ctx, envelope); err != nil {
		t.Fatal(err)
	}

	report, err := Build(ctx, Options{Accounts: accountStore, Tasks: tasks, Datasets: datasets})
	if err != nil {
		t.Fatal(err)
	}
	if report.Accounts.Total != 2 || report.Accounts.Active != 1 || report.Accounts.ReauthRequired != 1 ||
		report.Accounts.OldestReauthRequiredAt == nil {
		t.Fatalf("accounts = %+v", report.Accounts)
	}
	if report.Tasks.Total != 3 || report.Tasks.Pending != 1 || report.Tasks.Running != 1 ||
		report.Tasks.NeedsHuman != 1 || report.Tasks.ExpiredLeases != 1 ||
		report.Tasks.OldestPendingAt == nil || report.Tasks.OldestNeedsHumanAt == nil {
		t.Fatalf("tasks = %+v", report.Tasks)
	}
	found := false
	for _, ds := range report.Datasets {
		if ds.Dataset == dataset.DatasetXiaohongshuNote {
			found = true
			if ds.Returned != 1 || ds.Total == nil || *ds.Total != 1 || !ds.Truncated || ds.Complete {
				t.Fatalf("note summary = %+v", ds)
			}
		}
	}
	if !found {
		t.Fatalf("note dataset missing from %+v", report.Datasets)
	}
}
