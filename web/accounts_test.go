// +----------------------------------------------------------------------
// | LionRPA Web Channel
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: web/accounts_test
// +----------------------------------------------------------------------
package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/darkerjoe/liongo-modules/browser"
	"github.com/darkerjoe/lionrpa/account"
	"github.com/darkerjoe/lionrpa/channel"
)

func TestAccountChannelRejectsRawProfile(t *testing.T) {
	executable := findBrowser()
	if executable == "" {
		t.Skip("Chrome/Chromium not installed; set LIONGO_BROWSER_PATH to run browser integration")
	}
	ctx := context.Background()
	store, err := account.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	acct, err := store.Create(ctx, account.CreateInput{
		ConsumerID: "test", Platform: "wechat", Product: "videos", Label: "test",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	manager := testBrowserManagerWithRoot(t, executable, t.TempDir())
	defer manager.Close()
	accountManager, err := LoadAccounts(ctx, store, manager)
	if err != nil {
		t.Fatalf("LoadAccounts: %v", err)
	}
	channelAdapter, err := New(manager, Options{Accounts: accountManager})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := channelAdapter.Open(ctx, channel.OpenOptions{Profile: acct.ProfileRef}); err == nil {
		t.Fatal("Open with raw profile succeeded in account mode")
	}
	if _, err := channelAdapter.Open(ctx, channel.OpenOptions{AccountID: acct.ID, Profile: acct.ProfileRef}); err == nil {
		t.Fatal("Open with account_id and raw profile succeeded")
	}
}

func TestAccountProfilePersistsAcrossManagerRestart(t *testing.T) {
	executable := findBrowser()
	if executable == "" {
		t.Skip("Chrome/Chromium not installed; set LIONGO_BROWSER_PATH to run browser integration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><html><body>persistent profile test</body></html>`)
	}))
	defer server.Close()

	store, err := account.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	acct, err := store.Create(ctx, account.CreateInput{
		ConsumerID: "test", Platform: "wechat", Product: "videos", Label: "persistent",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	profileRoot := t.TempDir()

	// First run: write state into the account's persistent browser profile.
	manager, err := browser.NewManager(browser.ManagerOptions{
		ExecutablePath: executable, AutoDownloadBrowser: false, UserDataRoot: profileRoot,
		Headless: true, NoSandbox: true, MaxWorkers: 1, IdleTimeout: 30 * time.Second,
		HealthCheckInterval: 30 * time.Second, PagePoolSize: 2,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	accountManager, err := LoadAccounts(ctx, store, manager)
	if err != nil {
		_ = manager.Close()
		t.Fatalf("LoadAccounts: %v", err)
	}
	channelAdapter, err := New(manager, Options{Accounts: accountManager})
	if err != nil {
		_ = manager.Close()
		t.Fatalf("New: %v", err)
	}
	session, err := channelAdapter.Open(ctx, channel.OpenOptions{AccountID: acct.ID, Target: server.URL})
	if err != nil {
		_ = manager.Close()
		t.Fatalf("first Open: %v", err)
	}
	if _, err := session.Execute(ctx, channel.Action{
		Name:   ActionEval,
		Params: json.RawMessage(`{"expression":"localStorage.setItem('rpa:test', 'persisted')"}`),
	}); err != nil {
		t.Fatalf("set localStorage: %v", err)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := manager.Close(); err != nil {
		t.Fatalf("first manager Close: %v", err)
	}

	// Second manager, same persistent profile root: state must still exist.
	manager, err = browser.NewManager(browser.ManagerOptions{
		ExecutablePath: executable, AutoDownloadBrowser: false, UserDataRoot: profileRoot,
		Headless: true, NoSandbox: true, MaxWorkers: 1, IdleTimeout: 30 * time.Second,
		HealthCheckInterval: 30 * time.Second, PagePoolSize: 2,
	})
	if err != nil {
		t.Fatalf("second NewManager: %v", err)
	}
	defer manager.Close()
	accountManager, err = LoadAccounts(ctx, store, manager)
	if err != nil {
		t.Fatalf("second LoadAccounts: %v", err)
	}
	channelAdapter, err = New(manager, Options{Accounts: accountManager})
	if err != nil {
		t.Fatalf("second New: %v", err)
	}
	session, err = channelAdapter.Open(ctx, channel.OpenOptions{AccountID: acct.ID, Target: server.URL})
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer session.Close()
	obs, err := session.Execute(ctx, channel.Action{
		Name:   ActionEval,
		Params: json.RawMessage(`{"expression":"localStorage.getItem('rpa:test')"}`),
	})
	if err != nil {
		t.Fatalf("read localStorage: %v", err)
	}
	var value string
	if err := json.Unmarshal(obs.Data, &value); err != nil || value != "persisted" {
		t.Fatalf("persistent profile value = %s err=%v", obs.Data, err)
	}
}

func testBrowserManagerWithRoot(t *testing.T, executable, root string) *browser.Manager {
	t.Helper()
	manager, err := browser.NewManager(browser.ManagerOptions{
		ExecutablePath: executable, AutoDownloadBrowser: false, UserDataRoot: root,
		Headless: true, NoSandbox: true, MaxWorkers: 1, IdleTimeout: 30 * time.Second,
		HealthCheckInterval: 30 * time.Second, PagePoolSize: 2,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	return manager
}
