// +----------------------------------------------------------------------
// | LionRPA Web Channel
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: web/accounts_locker_test
// +----------------------------------------------------------------------
package web

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/darkerjoe/lionrpa/account"
	"github.com/darkerjoe/lionrpa/channel"
)

type fakeAccountLocker struct {
	mu       sync.Mutex
	acquired int
	released int
	err      error
}

func (l *fakeAccountLocker) Acquire(context.Context, string) (account.Lease, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err != nil {
		return nil, l.err
	}
	l.acquired++
	return &fakeAccountLease{locker: l}, nil
}

type fakeAccountLease struct {
	locker *fakeAccountLocker
	once   sync.Once
}

func (l *fakeAccountLease) Release() error {
	l.once.Do(func() {
		l.locker.mu.Lock()
		l.locker.released++
		l.locker.mu.Unlock()
	})
	return nil
}

func TestAccountChannelAcquiresAndReleasesProfileLocker(t *testing.T) {
	executable := findBrowser()
	if executable == "" {
		t.Skip("Chrome/Chromium not installed; set LIONGO_BROWSER_PATH to run browser integration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	store, err := account.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	acct, err := store.Create(ctx, account.CreateInput{ConsumerID: "test", Platform: "wechat", Product: "videos"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	manager := testBrowserManagerWithRoot(t, executable, t.TempDir())
	defer manager.Close()
	accountManager, err := LoadAccounts(ctx, store, manager)
	if err != nil {
		t.Fatalf("LoadAccounts: %v", err)
	}
	locker := &fakeAccountLocker{}
	channelAdapter, err := New(manager, Options{Accounts: accountManager, AccountLocker: locker})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	session, err := channelAdapter.Open(ctx, channel.OpenOptions{AccountID: acct.ID})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if locker.acquired != 1 || locker.released != 0 {
		t.Fatalf("locker while open: acquired=%d released=%d", locker.acquired, locker.released)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if locker.released != 1 {
		t.Fatalf("locker after close: released=%d", locker.released)
	}

	failing := &fakeAccountLocker{err: errors.New("lock denied")}
	blocked, err := New(manager, Options{Accounts: accountManager, AccountLocker: failing})
	if err != nil {
		t.Fatalf("New blocked: %v", err)
	}
	if _, err := blocked.Open(ctx, channel.OpenOptions{AccountID: acct.ID}); err == nil {
		t.Fatal("Open succeeded while profile lock denied")
	}
}
