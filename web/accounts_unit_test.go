// +----------------------------------------------------------------------
// | LionRPA Web Channel
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: web/accounts_unit_test
// +----------------------------------------------------------------------
package web

import (
	"context"
	"errors"
	"testing"

	"github.com/darkerjoe/liongo-modules/browser"
	"github.com/darkerjoe/lionrpa/account"
)

type fakeAccountStore struct {
	accounts []account.Account
	err      error
}

func (s *fakeAccountStore) Create(context.Context, account.CreateInput) (account.Account, error) {
	return account.Account{}, errors.New("not implemented")
}
func (s *fakeAccountStore) Get(context.Context, string) (account.Account, error) {
	return account.Account{}, errors.New("not implemented")
}
func (s *fakeAccountStore) List(context.Context) ([]account.Account, error) {
	return s.accounts, s.err
}
func (s *fakeAccountStore) Update(context.Context, account.Account) (account.Account, error) {
	return account.Account{}, errors.New("not implemented")
}
func (s *fakeAccountStore) Delete(context.Context, string) error {
	return errors.New("not implemented")
}

func TestLoadAccountsValidation(t *testing.T) {
	ctx := context.Background()
	manager := &browser.Manager{}
	store := &fakeAccountStore{}
	if _, err := LoadAccounts(ctx, nil, manager); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("nil store error = %v", err)
	}
	if _, err := LoadAccounts(ctx, store, nil); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("nil manager error = %v", err)
	}
	store.err = errors.New("list failed")
	if _, err := LoadAccounts(ctx, store, manager); err == nil {
		t.Fatal("LoadAccounts with list error succeeded")
	}
}

func TestLoadAccountsFiltersDisabledAndRejectsDuplicateProfiles(t *testing.T) {
	ctx := context.Background()
	manager := &browser.Manager{}
	store := &fakeAccountStore{accounts: []account.Account{
		{ID: "acc-1", ProfileRef: "profile-1", Label: "one", Status: account.StatusActive},
		{ID: "acc-2", ProfileRef: "profile-2", Label: "two", Status: account.StatusPendingLogin},
		{ID: "acc-3", ProfileRef: "profile-3", Label: "three", Status: account.StatusDisabled},
	}}
	loaded, err := LoadAccounts(ctx, store, manager)
	if err != nil {
		t.Fatalf("LoadAccounts: %v", err)
	}
	if got := loaded.List(); len(got) != 2 {
		t.Fatalf("registered accounts = %#v", got)
	}

	duplicate := &fakeAccountStore{accounts: []account.Account{
		{ID: "acc-1", ProfileRef: "same-profile", Status: account.StatusActive},
		{ID: "acc-2", ProfileRef: "same-profile", Status: account.StatusActive},
	}}
	if _, err := LoadAccounts(ctx, duplicate, manager); err == nil {
		t.Fatal("LoadAccounts with duplicate profile succeeded")
	}
}
