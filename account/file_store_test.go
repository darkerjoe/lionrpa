// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: account/file_store_test
// +----------------------------------------------------------------------
package account_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/darkerjoe/lionrpa/account"
)

func TestFileStoreLifecycle(t *testing.T) {
	dir := t.TempDir()
	store, err := account.NewFileStore(dir)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	ctx := context.Background()
	created, err := store.Create(ctx, account.CreateInput{
		ConsumerID: "dayushijie",
		Platform:   "wechat",
		Product:    "videos",
		Label:      "主号",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if !regexp.MustCompile(`^acc-[0-9a-f]{32}$`).MatchString(created.ID) ||
		!regexp.MustCompile(`^prof-[0-9a-f]{32}$`).MatchString(created.ProfileRef) {
		t.Fatalf("generated IDs = %q / %q", created.ID, created.ProfileRef)
	}
	if created.Status != account.StatusPendingLogin || created.CreatedAt.IsZero() {
		t.Fatalf("created account = %#v", created)
	}

	got, err := store.Get(ctx, created.ID)
	if err != nil || got.Label != "主号" {
		t.Fatalf("Get = %#v, %v", got, err)
	}
	list, err := store.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("List = %#v, %v", list, err)
	}

	updated := got
	updated.Label = "主号-改"
	updated.Status = account.StatusActive
	updated, err = store.Update(ctx, updated)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.ID != got.ID || updated.ProfileRef != got.ProfileRef || updated.Label != "主号-改" || updated.Status != account.StatusActive {
		t.Fatalf("updated = %#v", updated)
	}

	immutable := updated
	immutable.ProfileRef = "prof-" + "00000000000000000000000000000000"
	if _, err := store.Update(ctx, immutable); !errors.Is(err, account.ErrInvalid) {
		t.Fatalf("immutable Update error = %v", err)
	}

	if err := store.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Get(ctx, created.ID); !errors.Is(err, account.ErrNotFound) {
		t.Fatalf("Get after Delete error = %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Reopen the same directory and verify metadata persistence.
	store, err = account.NewFileStore(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	persisted, err := store.Create(ctx, account.CreateInput{
		ConsumerID: "dayushijie", Platform: "wechat", Product: "videos", Label: "持久化",
	})
	if err != nil {
		t.Fatalf("Create persisted: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close persisted: %v", err)
	}
	store, err = account.NewFileStore(dir)
	if err != nil {
		t.Fatalf("reopen persisted: %v", err)
	}
	defer store.Close()
	if got, err := store.Get(ctx, persisted.ID); err != nil || got.Label != "持久化" {
		t.Fatalf("persisted Get = %#v, %v", got, err)
	}
}

func TestFileStoreMultipleAccounts(t *testing.T) {
	store, err := account.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	first, err := store.Create(ctx, account.CreateInput{
		ConsumerID: "dayushijie", Platform: "wechat", Product: "videos", Label: "主号",
	})
	if err != nil {
		t.Fatalf("first Create: %v", err)
	}
	second, err := store.Create(ctx, account.CreateInput{
		ConsumerID: "dayushijie", Platform: "wechat", Product: "videos", Label: "矩阵号",
	})
	if err != nil {
		t.Fatalf("second Create: %v", err)
	}
	if first.ID == second.ID || first.ProfileRef == second.ProfileRef {
		t.Fatalf("accounts share identity: %#v / %#v", first, second)
	}
	list, err := store.List(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("List = %#v, %v", list, err)
	}
}

func TestFileStoreContextsErrorsAndCorruption(t *testing.T) {
	dir := t.TempDir()
	store, err := account.NewFileStore(dir)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	if _, err := account.NewFileStore(" "); !errors.Is(err, account.ErrInvalid) {
		t.Fatalf("empty dir error = %v", err)
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := store.Create(canceled, account.CreateInput{ConsumerID: "c", Platform: "p", Product: "x"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Create error = %v", err)
	}
	if _, err := store.Get(canceled, "acc-"+"00000000000000000000000000000000"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Get error = %v", err)
	}
	if _, err := store.List(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled List error = %v", err)
	}
	if _, err := store.Update(canceled, account.Account{ID: "acc-" + "00000000000000000000000000000000"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Update error = %v", err)
	}
	if err := store.Delete(canceled, "acc-"+"00000000000000000000000000000000"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Delete error = %v", err)
	}

	ctx := context.Background()
	created, err := store.Create(ctx, account.CreateInput{
		ConsumerID: "dayushijie", Platform: "wechat", Product: "videos", Label: "x",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	badStatus := created
	badStatus.Status = account.Status("unknown")
	if _, err := store.Update(ctx, badStatus); !errors.Is(err, account.ErrInvalid) {
		t.Fatalf("invalid status Update error = %v", err)
	}
	unknown := created
	unknown.ID = "acc-" + "00000000000000000000000000000000"
	if _, err := store.Update(ctx, unknown); !errors.Is(err, account.ErrNotFound) {
		t.Fatalf("unknown Update error = %v", err)
	}

	corruptID := "acc-" + "11111111111111111111111111111111"
	corruptPath := filepath.Join(dir, "accounts", corruptID+".json")
	if err := os.WriteFile(corruptPath, []byte("{"), 0o600); err != nil {
		t.Fatalf("write corrupt account: %v", err)
	}
	if _, err := store.Get(ctx, corruptID); err == nil {
		t.Fatal("Get corrupt account succeeded")
	}
	if _, err := store.List(ctx); err == nil {
		t.Fatal("List with corrupt account succeeded")
	}
}

func TestFileStoreMetadataLock(t *testing.T) {
	root := t.TempDir()
	store, err := account.NewFileStore(root)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	created, err := store.Create(ctx, account.CreateInput{ConsumerID: "c", Platform: "p", Product: "x"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	lockPath := filepath.Join(root, "accounts", ".lock")
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatalf("write stale lock: %v", err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(lockPath, old, old); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	created.Label = "stale-steal"
	updated, err := store.Update(ctx, created)
	if err != nil || updated.Label != "stale-steal" {
		t.Fatalf("Update stale lock = %+v, %v", updated, err)
	}
	if _, err := os.Stat(lockPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale lock not cleaned: %v", err)
	}

	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatalf("write active lock: %v", err)
	}
	waitCtx, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	if _, err := store.Update(waitCtx, updated); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Update active lock error = %v", err)
	}
	_ = os.Remove(lockPath)
}

func TestFileStoreValidationAndPaths(t *testing.T) {
	store, err := account.NewFileStore(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	ctx := context.Background()

	if _, err := store.Create(ctx, account.CreateInput{}); !errors.Is(err, account.ErrInvalid) {
		t.Fatalf("empty Create error = %v", err)
	}
	for _, id := range []string{"", "../escape", `..\\escape`, "acc-short", "acc-" + "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"} {
		if _, err := store.Get(ctx, id); !errors.Is(err, account.ErrInvalid) {
			t.Fatalf("Get(%q) error = %v, want ErrInvalid", id, err)
		}
	}
	if _, err := store.Get(ctx, "acc-"+"00000000000000000000000000000000"); !errors.Is(err, account.ErrNotFound) {
		t.Fatalf("unknown Get error = %v", err)
	}
	if err := store.Delete(ctx, "acc-"+"00000000000000000000000000000000"); !errors.Is(err, account.ErrNotFound) {
		t.Fatalf("unknown Delete error = %v", err)
	}
}
