// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: account/file_locker_test
// +----------------------------------------------------------------------
package account_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/darkerjoe/lionrpa/account"
)

const testAccountID = "acc-00000000000000000000000000000000"

func TestFileLockerAcquireHeartbeatAndContention(t *testing.T) {
	root := t.TempDir()
	locker, err := account.NewFileLocker(root, account.FileLockerOptions{
		Lease: 60 * time.Millisecond, Heartbeat: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewFileLocker: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	lease, err := locker.Acquire(context.Background(), testAccountID)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	if _, err := locker.Acquire(ctx, testAccountID); err == nil {
		t.Fatal("second Acquire succeeded while lease held")
	}
	// Hold longer than the raw lease; the heartbeat should keep it alive.
	time.Sleep(120 * time.Millisecond)
	ctx2, cancel2 := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel2()
	if _, err := locker.Acquire(ctx2, testAccountID); err == nil {
		t.Fatal("Acquire stole a heartbeat-refreshed lease")
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("idempotent Release: %v", err)
	}
	ctx3, cancel3 := context.WithTimeout(context.Background(), time.Second)
	defer cancel3()
	lease2, err := locker.Acquire(ctx3, testAccountID)
	if err != nil {
		t.Fatalf("Acquire after release: %v", err)
	}
	_ = lease2.Release()
}

func TestFileLockerStealsStaleLockAndRejectsInvalidID(t *testing.T) {
	root := t.TempDir()
	locker, err := account.NewFileLocker(root, account.FileLockerOptions{Lease: 30 * time.Millisecond, Heartbeat: 5 * time.Millisecond})
	if err != nil {
		t.Fatalf("NewFileLocker: %v", err)
	}
	path := filepath.Join(root, "locks", testAccountID+".lock")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	old := time.Now().Add(-time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	lease, err := locker.Acquire(context.Background(), testAccountID)
	if err != nil {
		t.Fatalf("Acquire stale: %v", err)
	}
	_ = lease.Release()
	if _, err := locker.Acquire(context.Background(), "not-an-account"); !errors.Is(err, account.ErrInvalid) {
		t.Fatalf("invalid account ID error = %v", err)
	}
}

func TestNewFileLockerValidation(t *testing.T) {
	if _, err := account.NewFileLocker("", account.FileLockerOptions{}); !errors.Is(err, account.ErrInvalid) {
		t.Fatalf("empty root error = %v", err)
	}
	if _, err := account.NewFileLocker(t.TempDir(), account.FileLockerOptions{Lease: 10 * time.Second, Heartbeat: 10 * time.Second}); !errors.Is(err, account.ErrInvalid) {
		t.Fatalf("invalid heartbeat error = %v", err)
	}
}
