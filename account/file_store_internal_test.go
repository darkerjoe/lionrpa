// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: account/file_store_internal_test
// +----------------------------------------------------------------------
package account

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateAccountBranches(t *testing.T) {
	valid := Account{
		ID:         "acc-" + "00000000000000000000000000000000",
		ConsumerID: "dayushijie",
		Platform:   "wechat",
		Product:    "videos",
		ProfileRef: "prof-" + "00000000000000000000000000000000",
		Status:     StatusPendingLogin,
	}
	if err := validateAccount(valid); err != nil {
		t.Fatalf("valid account: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*Account)
	}{
		{"bad id", func(a *Account) { a.ID = "bad" }},
		{"bad profile", func(a *Account) { a.ProfileRef = "bad" }},
		{"missing consumer", func(a *Account) { a.ConsumerID = "" }},
		{"missing platform", func(a *Account) { a.Platform = "" }},
		{"missing product", func(a *Account) { a.Product = "" }},
		{"bad status", func(a *Account) { a.Status = Status("bad") }},
	}
	for _, item := range cases {
		account := valid
		item.mutate(&account)
		if err := validateAccount(account); err == nil {
			t.Fatalf("%s: validateAccount succeeded", item.name)
		}
	}
}

func TestFileStoreZeroValueAndIgnoredEntries(t *testing.T) {
	var zero FileStore
	if err := zero.Close(); err != nil {
		t.Fatalf("zero-value Close: %v", err)
	}

	dir := t.TempDir()
	store, err := NewFileStore(dir)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	if err := os.Mkdir(filepath.Join(dir, accountDirName, "ignored-dir"), 0o700); err != nil {
		t.Fatalf("mkdir ignored dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, accountDirName, "ignored.txt"), []byte("x"), 0o600); err != nil {
		t.Fatalf("write ignored entry: %v", err)
	}
	list, err := store.List(context.Background())
	if err != nil || len(list) != 0 {
		t.Fatalf("List = %#v, %v", list, err)
	}
}

func TestFileStoreInternalErrorBranches(t *testing.T) {
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	// Close is safe to call more than once.
	if err := store.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}

	ctx := context.Background()
	if err := ctxErr(ctx); err != nil {
		t.Fatalf("ctxErr(background) = %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := ctxErr(canceled); err == nil {
		t.Fatal("ctxErr(canceled) = nil")
	}

	fileDir := t.TempDir()
	filePath := filepath.Join(fileDir, "not-a-directory")
	if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if _, err := NewFileStore(filePath); err == nil {
		t.Fatal("NewFileStore(file) succeeded")
	}

	blockedDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(blockedDir, accountDirName), []byte("x"), 0o600); err != nil {
		t.Fatalf("write blocked accounts path: %v", err)
	}
	if _, err := NewFileStore(blockedDir); err == nil {
		t.Fatal("NewFileStore with accounts file succeeded")
	}

	store, err = NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	if _, err := store.Create(ctx, CreateInput{ConsumerID: "c", Platform: "p", Product: "x"}); err != nil {
		t.Fatalf("Create: %v", err)
	}
}
