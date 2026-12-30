// +----------------------------------------------------------------------
// | LionRPA Web Channel
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: web/accounts
// +----------------------------------------------------------------------
package web

import (
	"context"
	"fmt"

	"github.com/darkerjoe/liongo-modules/browser"
	"github.com/darkerjoe/lionrpa/account"
)

// LoadAccounts loads persistent account metadata into a browser.AccountManager.
// Disabled accounts are not registered.
//
// The caller must pass a browser.Manager configured with a persistent
// UserDataRoot. The account ProfileRef is used as the browser profile name.
func LoadAccounts(
	ctx context.Context,
	store account.Store,
	manager *browser.Manager,
) (*browser.AccountManager, error) {
	if store == nil {
		return nil, fmt.Errorf("%w: account store is required", ErrInvalidConfig)
	}
	if manager == nil {
		return nil, fmt.Errorf("%w: browser manager is required", ErrInvalidConfig)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	accounts, err := store.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("web: list accounts: %w", err)
	}
	accountManager, err := browser.NewAccountManager(manager)
	if err != nil {
		return nil, fmt.Errorf("web: create browser account manager: %w", err)
	}
	for _, item := range accounts {
		if item.Status == account.StatusDisabled {
			continue
		}
		if err := accountManager.Register(browser.Account{
			ID:      item.ID,
			Profile: item.ProfileRef,
			Label:   item.Label,
		}); err != nil {
			return nil, fmt.Errorf("web: register account %s: %w", item.ID, err)
		}
	}
	return accountManager, nil
}
