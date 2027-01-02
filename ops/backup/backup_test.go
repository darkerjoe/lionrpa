// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: ops/backup/backup_test
// +----------------------------------------------------------------------
package backup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBackupAndRestoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	sourceBase := t.TempDir()
	sources := Sources{
		AccountRoot:  filepath.Join(sourceBase, "account-store"),
		TasksRoot:    filepath.Join(sourceBase, "task-store"),
		DatasetsRoot: filepath.Join(sourceBase, "datasets"),
		BrowserRoot:  filepath.Join(sourceBase, "browser"),
		AuditPath:    filepath.Join(sourceBase, "audit", "api.jsonl"),
	}
	writeBackupFixture(t, sources)

	backupDir := filepath.Join(t.TempDir(), "backup")
	manifest, err := Create(ctx, Options{Sources: sources, Output: backupDir, Now: func() time.Time { return time.Unix(100, 0).UTC() }})
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Version != Version || len(manifest.Roots) != 5 {
		t.Fatalf("manifest = %#v", manifest)
	}
	if _, err := os.Stat(filepath.Join(backupDir, "accounts", ".lock")); !os.IsNotExist(err) {
		t.Fatalf("lock file was backed up: %v", err)
	}
	if _, err := os.Stat(filepath.Join(backupDir, "tasks", "tmp-ignored")); !os.IsNotExist(err) {
		t.Fatalf("temp task was backed up: %v", err)
	}
	if _, err := os.Stat(filepath.Join(backupDir, "browser", "SingletonLock")); !os.IsNotExist(err) {
		t.Fatalf("browser lock was backed up: %v", err)
	}

	restoreBase := t.TempDir()
	targets := Sources{
		AccountRoot:  filepath.Join(restoreBase, "account-store"),
		TasksRoot:    filepath.Join(restoreBase, "task-store"),
		DatasetsRoot: filepath.Join(restoreBase, "datasets"),
		BrowserRoot:  filepath.Join(restoreBase, "browser"),
		AuditPath:    filepath.Join(restoreBase, "audit", "api.jsonl"),
	}
	if _, err := Restore(ctx, RestoreOptions{Sources: targets, BackupDir: backupDir}); err != nil {
		t.Fatal(err)
	}
	assertFile(t, filepath.Join(targets.AccountRoot, "accounts", "acc-1.json"), "account")
	assertFile(t, filepath.Join(targets.TasksRoot, "tasks", "task-1.json"), "task")
	assertFile(t, filepath.Join(targets.DatasetsRoot, "wechat.video", "note.json"), "dataset")
	assertFile(t, filepath.Join(targets.BrowserRoot, "Default", "Cookies"), "cookie")
	assertFile(t, targets.AuditPath, "audit")

	// A second restore into a now non-empty target is rejected without force.
	if _, err := Restore(ctx, RestoreOptions{Sources: targets, BackupDir: backupDir}); err == nil {
		t.Fatal("restore into non-empty target accepted")
	}
}

func TestRestoreForceKeepsOldTargets(t *testing.T) {
	sourceBase := t.TempDir()
	sources := Sources{
		AccountRoot:  filepath.Join(sourceBase, "account-store"),
		TasksRoot:    filepath.Join(sourceBase, "task-store"),
		DatasetsRoot: filepath.Join(sourceBase, "datasets"),
		BrowserRoot:  filepath.Join(sourceBase, "browser"),
		AuditPath:    filepath.Join(sourceBase, "audit", "api.jsonl"),
	}
	writeBackupFixture(t, sources)
	backupDir := filepath.Join(t.TempDir(), "backup")
	if _, err := Create(context.Background(), Options{Sources: sources, Output: backupDir}); err != nil {
		t.Fatal(err)
	}
	restoreBase := t.TempDir()
	targets := Sources{
		AccountRoot:  filepath.Join(restoreBase, "account-store"),
		TasksRoot:    filepath.Join(restoreBase, "task-store"),
		DatasetsRoot: filepath.Join(restoreBase, "datasets"),
		BrowserRoot:  filepath.Join(restoreBase, "browser"),
		AuditPath:    filepath.Join(restoreBase, "audit", "api.jsonl"),
	}
	oldAccount := filepath.Join(targets.AccountRoot, "accounts", "old.json")
	mustMkdir(t, filepath.Dir(oldAccount))
	if err := os.WriteFile(oldAccount, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(context.Background(), RestoreOptions{Sources: targets, BackupDir: backupDir, Force: true, Now: func() time.Time { return time.Unix(200, 0).UTC() }}); err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(targets.AccountRoot, "accounts.pre-restore-*", "old.json"))
	if err != nil || len(matches) == 0 {
		t.Fatalf("old target not preserved: %v, %v", matches, err)
	}
	assertFile(t, filepath.Join(targets.AccountRoot, "accounts", "acc-1.json"), "account")
}

func TestRestoreRejectsTamperedBackup(t *testing.T) {
	sourceBase := t.TempDir()
	sources := Sources{
		AccountRoot:  filepath.Join(sourceBase, "account-store"),
		TasksRoot:    filepath.Join(sourceBase, "task-store"),
		DatasetsRoot: filepath.Join(sourceBase, "datasets"),
		BrowserRoot:  filepath.Join(sourceBase, "browser"),
	}
	writeBackupFixture(t, sources)
	backupDir := filepath.Join(t.TempDir(), "backup")
	if _, err := Create(context.Background(), Options{Sources: sources, Output: backupDir}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backupDir, "accounts", "acc-1.json"), []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	restoreBase := t.TempDir()
	targets := Sources{
		AccountRoot:  filepath.Join(restoreBase, "account-store"),
		TasksRoot:    filepath.Join(restoreBase, "task-store"),
		DatasetsRoot: filepath.Join(restoreBase, "datasets"),
		BrowserRoot:  filepath.Join(restoreBase, "browser"),
	}
	if _, err := Restore(context.Background(), RestoreOptions{Sources: targets, BackupDir: backupDir}); err == nil {
		t.Fatal("tampered backup accepted")
	}
	if _, err := os.Stat(filepath.Join(targets.AccountRoot, "accounts")); !os.IsNotExist(err) {
		t.Fatalf("restore created a target before verification: %v", err)
	}
}

func writeBackupFixture(t *testing.T, sources Sources) {
	t.Helper()
	mustMkdir(t, filepath.Join(sources.AccountRoot, "accounts"))
	mustMkdir(t, filepath.Join(sources.TasksRoot, "tasks"))
	mustMkdir(t, filepath.Join(sources.DatasetsRoot, "wechat.video"))
	mustMkdir(t, filepath.Join(sources.DatasetsRoot, ".meta"))
	mustMkdir(t, filepath.Join(sources.BrowserRoot, "Default"))
	mustMkdir(t, filepath.Dir(sources.AuditPath))
	writeFixtureFile(t, filepath.Join(sources.AccountRoot, "accounts", "acc-1.json"), "account")
	writeFixtureFile(t, filepath.Join(sources.AccountRoot, "accounts", ".lock"), "lock")
	writeFixtureFile(t, filepath.Join(sources.TasksRoot, "tasks", "task-1.json"), "task")
	writeFixtureFile(t, filepath.Join(sources.TasksRoot, "tasks", "tmp-ignored"), "tmp")
	writeFixtureFile(t, filepath.Join(sources.DatasetsRoot, "wechat.video", "note.json"), "dataset")
	writeFixtureFile(t, filepath.Join(sources.DatasetsRoot, ".meta", "store.json"), "meta")
	writeFixtureFile(t, filepath.Join(sources.BrowserRoot, "Default", "Cookies"), "cookie")
	writeFixtureFile(t, filepath.Join(sources.BrowserRoot, "SingletonLock"), "lock")
	if sources.AuditPath != "" {
		writeFixtureFile(t, sources.AuditPath, "audit")
	}
}

func writeFixtureFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

func assertFile(t *testing.T, path, content string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != content {
		t.Fatalf("%s = %q, want %q", path, data, content)
	}
}
