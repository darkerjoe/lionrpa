// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: account/account
// +----------------------------------------------------------------------
// Package account defines platform execution accounts and the file-backed
// account registry used by the RPA runtime.
//
// Account metadata contains no cookies, passwords, QR codes or browser profiles.
// The profile itself is kept separately in the browser data root and is
// referenced by ProfileRef only.
package account

import (
	"context"
	"errors"
	"time"
)

// Status is the lifecycle/login state of a platform account.
type Status string

const (
	// StatusPendingLogin means the account exists but has not completed login.
	StatusPendingLogin Status = "pending_login"
	// StatusActive means the profile is expected to be logged in.
	StatusActive Status = "active"
	// StatusReauthRequired means the login expired and requires human re-login.
	StatusReauthRequired Status = "reauth_required"
	// StatusDisabled means the account may not be used.
	StatusDisabled Status = "disabled"
)

// Account is one execution account owned by a consumer project.
//
// User ownership (for example LionIAM subject binding) is intentionally not
// stored here. The consumer project owns that business binding.
type Account struct {
	ID                string     `json:"id"`
	ConsumerID        string     `json:"consumer_id"`
	Platform          string     `json:"platform"`
	Product           string     `json:"product"`
	Label             string     `json:"label,omitempty"`
	ProfileRef        string     `json:"profile_ref"`
	ExternalAccountID string     `json:"external_account_id,omitempty"`
	Status            Status     `json:"status"`
	LastLoginAt       *time.Time `json:"last_login_at,omitempty"`
	LastVerifiedAt    *time.Time `json:"last_verified_at,omitempty"`
	LastUsedAt        *time.Time `json:"last_used_at,omitempty"`
	LastCheckAt       *time.Time `json:"last_check_at,omitempty"`
	NextCheckAt       *time.Time `json:"next_check_at,omitempty"`
	ReauthRequiredAt  *time.Time `json:"reauth_required_at,omitempty"`
	LastAlertAt       *time.Time `json:"last_alert_at,omitempty"`
	CheckFailures     int        `json:"check_failures,omitempty"`
	FailureReason     string     `json:"failure_reason,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// CreateInput describes a new execution account. The store generates ID and
// ProfileRef.
type CreateInput struct {
	ConsumerID        string
	Platform          string
	Product           string
	Label             string
	ExternalAccountID string
}

// Store is the account registry contract. Implementations must be safe for
// concurrent use within one process.
type Store interface {
	Create(ctx context.Context, input CreateInput) (Account, error)
	Get(ctx context.Context, id string) (Account, error)
	List(ctx context.Context) ([]Account, error)
	Update(ctx context.Context, account Account) (Account, error)
	Delete(ctx context.Context, id string) error
}

var (
	// ErrNotFound reports an unknown account ID.
	ErrNotFound = errors.New("rpa: account not found")
	// ErrInvalid reports invalid account data.
	ErrInvalid = errors.New("rpa: invalid account")
	// ErrExists reports an account/profile collision.
	ErrExists = errors.New("rpa: account already exists")
)
