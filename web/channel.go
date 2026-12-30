// +----------------------------------------------------------------------
// | LionRPA Web Channel
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: web/channel
// +----------------------------------------------------------------------
// Package web adapts the Liongo browser runtime to the RPA Channel SPI.
package web

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/darkerjoe/liongo-modules/browser"
	"github.com/darkerjoe/lionrpa/account"
	"github.com/darkerjoe/lionrpa/channel"
)

const (
	// DefaultName is the default channel descriptor name.
	DefaultName = "web"
)

// Options configures a Web channel. The browser Manager is owned by the caller.
type Options struct {
	Name         string
	Capabilities []channel.Capability
	// Accounts enables account-ID based opening through browser.AccountManager.
	// When set, production workflows pass OpenOptions.AccountID and the channel
	// acquires a per-account exclusive session.
	Accounts *browser.AccountManager
	// AccountLocker adds a cross-process exclusive lease around account sessions.
	// Nil preserves the in-process-only behavior for tests/low-level callers.
	AccountLocker account.Locker
}

// Channel is the Web execution channel. It does not own the browser Manager;
// the caller must close the Manager when the runtime stops.
type Channel struct {
	backend       backend
	accounts      *browser.AccountManager
	accountLocker account.Locker
	descriptor    channel.Descriptor
	nextID        atomic.Uint64
}

var (
	// ErrInvalidConfig reports missing or invalid adapter configuration.
	ErrInvalidConfig = errors.New("web: invalid configuration")
	// ErrUnsupportedAction reports an action or query the Web adapter does not handle.
	ErrUnsupportedAction = errors.New("web: unsupported action")
	// ErrInvalidParams reports malformed or incomplete action/query parameters.
	ErrInvalidParams = errors.New("web: invalid parameters")
)

var (
	_ channel.Channel = (*Channel)(nil)
	_ channel.Session = (*Session)(nil)
)

// New creates a Web channel backed by the provided browser Manager.
func New(manager *browser.Manager, opts Options) (*Channel, error) {
	if manager == nil {
		return nil, fmt.Errorf("%w: browser manager is required", ErrInvalidConfig)
	}
	return newChannel(&browserBackend{manager: manager}, opts)
}

// newChannel is also used by tests with a fake backend.
func newChannel(b backend, opts Options) (*Channel, error) {
	if b == nil {
		return nil, fmt.Errorf("%w: backend is required", ErrInvalidConfig)
	}
	name := opts.Name
	if name == "" {
		name = DefaultName
	}
	caps := opts.Capabilities
	if len(caps) == 0 {
		caps = []channel.Capability{"web.dom", "web.eval", "web.upload"}
	}
	return &Channel{
		backend:       b,
		accounts:      opts.Accounts,
		accountLocker: opts.AccountLocker,
		descriptor: channel.Descriptor{
			Name:         name,
			Kind:         channel.KindWeb,
			Capabilities: append([]channel.Capability(nil), caps...),
		},
	}, nil
}

// Descriptor returns the channel descriptor.
func (c *Channel) Descriptor() channel.Descriptor {
	if c == nil {
		return channel.Descriptor{}
	}
	desc := c.descriptor
	desc.Capabilities = append([]channel.Capability(nil), desc.Capabilities...)
	return desc
}

// Open opens one browser context and page. Target, when non-empty, is a URL to
// navigate to. When Accounts is configured, AccountID must be supplied and
// identifies a registered execution account. Otherwise Profile selects a
// low-level persistent browser profile.
func (c *Channel) Open(ctx context.Context, options channel.OpenOptions) (channel.Session, error) {
	if c == nil || c.backend == nil {
		return nil, fmt.Errorf("%w: channel is not initialized", channel.ErrInvalidChannel)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var p page
	var err error
	switch {
	case c.accounts != nil:
		if options.AccountID == "" {
			return nil, fmt.Errorf("%w: account_id is required when accounts are enabled", ErrInvalidParams)
		}
		if options.Profile != "" {
			return nil, fmt.Errorf("%w: profile must not be supplied with account_id", ErrInvalidParams)
		}
		var lease account.Lease
		if c.accountLocker != nil {
			lease, err = c.accountLocker.Acquire(ctx, options.AccountID)
			if err != nil {
				return nil, fmt.Errorf("web: acquire account profile lock: %w", err)
			}
		}
		releaseLease := func() error {
			if lease == nil {
				return nil
			}
			return lease.Release()
		}
		accountSession, acquireErr := c.accounts.Acquire(ctx, options.AccountID)
		if acquireErr != nil {
			_ = releaseLease()
			return nil, fmt.Errorf("web: acquire account: %w", acquireErr)
		}
		bp, pageErr := accountSession.NewPage(ctx)
		if pageErr != nil {
			closeErr := accountSession.Close()
			leaseErr := releaseLease()
			return nil, errors.Join(fmt.Errorf("web: create account page: %w", pageErr), closeErr, leaseErr)
		}
		p = &browserPage{
			Page: bp,
			cleanup: func() error {
				return errors.Join(accountSession.Close(), releaseLease())
			},
		}
	default:
		if options.AccountID != "" {
			return nil, fmt.Errorf("%w: account_id provided but account mode is not configured", ErrInvalidParams)
		}
		p, err = c.backend.Open(ctx, options.Profile)
		if err != nil {
			return nil, fmt.Errorf("web: open browser session: %w", err)
		}
	}
	if options.Target != "" {
		if err := p.Navigate(ctx, options.Target); err != nil {
			closeErr := p.Close()
			return nil, errors.Join(fmt.Errorf("web: navigate target: %w", err), closeErr)
		}
	}
	id := fmt.Sprintf("%s-%d", c.descriptor.Name, c.nextID.Add(1))
	return &Session{id: id, page: p}, nil
}
