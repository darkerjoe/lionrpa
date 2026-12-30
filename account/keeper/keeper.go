// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: account/keeper
// +----------------------------------------------------------------------
// Package keeper runs read-only account health checks and updates the file
// account registry. It is intended to be driven by the future RPA Worker /
// Account Keeper scheduler.
package keeper

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/darkerjoe/lionrpa/account"
	"github.com/darkerjoe/lionrpa/engine"
	"github.com/darkerjoe/lionrpa/human"
	rpaflow "github.com/darkerjoe/lionrpa/workflow"
)

const (
	// FailureLoginRequired means the check requested human re-login.
	FailureLoginRequired = "login_required"
	// FailureCheckError means the check workflow raised an error.
	FailureCheckError = "check_error"
	// FailureCheckFailed means the check workflow returned a non-success status.
	FailureCheckFailed = "check_failed"
	// FailureInvalidInput means the check input could not be built.
	FailureInvalidInput = "invalid_check_input"
)

// Options configures a Keeper.
type Options struct {
	Store    account.Store
	Engine   *engine.Engine
	Workflow string
	// Input builds the check-workflow input for one account. When nil, the
	// default is {"account_id":"..."}.
	Input func(account.Account) (json.RawMessage, error)
	// Now is the clock; tests may inject a deterministic clock.
	Now func() time.Time
	// Interval is the delay between Run cycles. RunOnce does not require it.
	Interval time.Duration
	// MaxJitter adds a random delay in [0, MaxJitter] to each Run cycle.
	MaxJitter time.Duration
	// OnResults is called after each successful RunOnce cycle.
	OnResults func([]CheckResult)
}

// CheckResult is the outcome of one account health check.
type CheckResult struct {
	AccountID string
	Status    rpaflow.Status
	Verified  bool
	Human     *human.Request
	Err       error
}

// Keeper performs per-account health checks. It uses the configured engine and
// a read-only workflow (for example wechat.videos.login). The engine should be
// configured with human.Unavailable for background runs so a check never blocks
// waiting for QR input; the returned CheckResult carries the human request.
type Keeper struct {
	store     account.Store
	engine    *engine.Engine
	workflow  string
	input     func(account.Account) (json.RawMessage, error)
	now       func() time.Time
	interval  time.Duration
	maxJitter time.Duration
	onResults func([]CheckResult)
	mu        sync.Mutex
}

// ErrInvalidKeeper reports invalid Keeper configuration.
var ErrInvalidKeeper = errors.New("rpa: invalid account keeper")

// New creates a Keeper.
func New(opts Options) (*Keeper, error) {
	if opts.Store == nil {
		return nil, fmt.Errorf("%w: account store is required", ErrInvalidKeeper)
	}
	if opts.Engine == nil {
		return nil, fmt.Errorf("%w: engine is required", ErrInvalidKeeper)
	}
	if opts.Workflow == "" {
		return nil, fmt.Errorf("%w: workflow is required", ErrInvalidKeeper)
	}
	if opts.Interval < 0 || opts.MaxJitter < 0 {
		return nil, fmt.Errorf("%w: interval and max jitter must not be negative", ErrInvalidKeeper)
	}
	input := opts.Input
	if input == nil {
		input = defaultInput
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Keeper{
		store:     opts.Store,
		engine:    opts.Engine,
		workflow:  opts.Workflow,
		input:     input,
		now:       now,
		interval:  opts.Interval,
		maxJitter: opts.MaxJitter,
		onResults: opts.OnResults,
	}, nil
}

// Run executes an immediate check and then repeats every Interval (plus random
// jitter) until ctx is canceled. A nil or non-positive Interval is invalid.
// A top-level error (for example a store List failure) ends Run; per-account
// errors are delivered through CheckResult and OnResults.
func (k *Keeper) Run(ctx context.Context) error {
	if k == nil {
		return ErrInvalidKeeper
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if k.interval <= 0 {
		return fmt.Errorf("%w: interval must be positive for Run", ErrInvalidKeeper)
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		results, err := k.RunOnce(ctx)
		if err != nil {
			return err
		}
		if k.onResults != nil {
			k.onResults(results)
		}
		delay := k.interval + randomJitter(k.maxJitter)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func randomJitter(max time.Duration) time.Duration {
	if max <= 0 {
		return 0
	}
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return 0
	}
	value := binary.LittleEndian.Uint64(raw[:])
	return time.Duration(value % uint64(max))
}

// RunOnce checks every active account once and updates its registry state.
// Pending, reauth_required and disabled accounts are skipped. Per-account
// errors are returned in CheckResult; a store List failure is returned as the
// top-level error.
func (k *Keeper) RunOnce(ctx context.Context) ([]CheckResult, error) {
	if k == nil {
		return nil, ErrInvalidKeeper
	}
	if ctx == nil {
		ctx = context.Background()
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	accounts, err := k.store.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("account keeper: list accounts: %w", err)
	}
	results := make([]CheckResult, 0, len(accounts))
	for _, item := range accounts {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		if item.Status != account.StatusActive {
			continue
		}
		result := CheckResult{AccountID: item.ID}
		input, inputErr := k.input(item)
		if inputErr != nil {
			result.Err = inputErr
			k.recordFailure(&item, FailureInvalidInput)
			result.Err = errors.Join(result.Err, k.save(ctx, item))
			results = append(results, result)
			continue
		}

		workflowResult, runErr := k.engine.Run(ctx, k.workflow, input)
		result.Status = workflowResult.Status
		result.Human = workflowResult.Human
		if runErr != nil {
			result.Err = runErr
			if ctx.Err() != nil {
				return results, ctx.Err()
			}
			k.recordFailure(&item, FailureCheckError)
			result.Err = errors.Join(result.Err, k.save(ctx, item))
			results = append(results, result)
			continue
		}

		switch workflowResult.Status {
		case rpaflow.StatusSucceeded:
			k.markVerified(&item)
			result.Verified = true
		case rpaflow.StatusNeedsHuman:
			k.markReauth(&item)
		default:
			k.recordFailure(&item, FailureCheckFailed)
		}
		if saveErr := k.save(ctx, item); saveErr != nil {
			result.Err = errors.Join(result.Err, saveErr)
		}
		results = append(results, result)
	}
	return results, nil
}

func (k *Keeper) markVerified(item *account.Account) {
	now := k.now().UTC()
	item.Status = account.StatusActive
	item.LastCheckAt = &now
	item.LastVerifiedAt = &now
	item.ReauthRequiredAt = nil
	item.FailureReason = ""
}

func (k *Keeper) markReauth(item *account.Account) {
	now := k.now().UTC()
	item.Status = account.StatusReauthRequired
	item.LastCheckAt = &now
	item.ReauthRequiredAt = &now
	item.FailureReason = FailureLoginRequired
}

func (k *Keeper) recordFailure(item *account.Account, reason string) {
	now := k.now().UTC()
	item.LastCheckAt = &now
	item.FailureReason = reason
}

func (k *Keeper) save(ctx context.Context, item account.Account) error {
	if _, err := k.store.Update(ctx, item); err != nil {
		return fmt.Errorf("account keeper: update account %s: %w", item.ID, err)
	}
	return nil
}

func defaultInput(item account.Account) (json.RawMessage, error) {
	return json.Marshal(map[string]string{"account_id": item.ID})
}
