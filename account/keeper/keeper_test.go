// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: account/keeper/keeper_test
// +----------------------------------------------------------------------
package keeper

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/darkerjoe/lionrpa/account"
	"github.com/darkerjoe/lionrpa/engine"
	"github.com/darkerjoe/lionrpa/human"
	rpaflow "github.com/darkerjoe/lionrpa/workflow"
)

type checkWorkflow struct {
	name     string
	outcomes map[string]rpaflow.Result
	errs     map[string]error
	calls    atomic.Int64
}

func (w *checkWorkflow) Name() string {
	if w.name != "" {
		return w.name
	}
	return "test.check"
}
func (w *checkWorkflow) Version() string     { return "0.1.0" }
func (w *checkWorkflow) Description() string { return "test account check" }
func (w *checkWorkflow) Maturity() rpaflow.Maturity {
	return rpaflow.MaturityExperimental
}
func (w *checkWorkflow) Risk() rpaflow.Risk {
	return rpaflow.Risk{Level: rpaflow.RiskLow}
}
func (w *checkWorkflow) InputSchema() json.RawMessage { return json.RawMessage(`{}`) }
func (w *checkWorkflow) Run(_ context.Context, _ rpaflow.Environment, raw json.RawMessage) (rpaflow.Result, error) {
	w.calls.Add(1)
	var input struct {
		AccountID string `json:"account_id"`
	}
	if err := json.Unmarshal(raw, &input); err != nil {
		return rpaflow.Result{}, err
	}
	if err := w.errs[input.AccountID]; err != nil {
		return rpaflow.Result{}, err
	}
	if result, ok := w.outcomes[input.AccountID]; ok {
		return result, nil
	}
	return rpaflow.Result{Status: rpaflow.StatusSucceeded}, nil
}

func TestKeeperRunOnceSelectsWorkflowPerAccount(t *testing.T) {
	ctx := context.Background()
	store, err := account.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	createActive := func(product string) account.Account {
		t.Helper()
		item, err := store.Create(ctx, account.CreateInput{ConsumerID: "c", Platform: "wechat", Product: product})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		item.Status = account.StatusActive
		item, err = store.Update(ctx, item)
		if err != nil {
			t.Fatalf("Update: %v", err)
		}
		return item
	}
	videos := createActive("videos")
	storeAccount := createActive("store-shop")
	videosWorkflow := &checkWorkflow{name: "test.videos"}
	storeWorkflow := &checkWorkflow{name: "test.store"}
	eng, err := engine.New(engine.Options{Workflows: []rpaflow.Workflow{videosWorkflow, storeWorkflow}})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	keeper, err := New(Options{
		Store: store, Engine: eng, Workflow: videosWorkflow.Name(),
		WorkflowFor: func(item account.Account) string {
			if item.Product == "store-shop" {
				return storeWorkflow.Name()
			}
			return videosWorkflow.Name()
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := keeper.RunOnce(ctx); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if videosWorkflow.calls.Load() != 1 || storeWorkflow.calls.Load() != 1 {
		t.Fatalf("workflow calls: videos=%d store=%d", videosWorkflow.calls.Load(), storeWorkflow.calls.Load())
	}
	if got, _ := store.Get(ctx, videos.ID); got.Status != account.StatusActive {
		t.Fatalf("videos account = %+v", got)
	}
	if got, _ := store.Get(ctx, storeAccount.ID); got.Status != account.StatusActive {
		t.Fatalf("store account = %+v", got)
	}
}

func TestKeeperRunOnceUpdatesAccountStates(t *testing.T) {
	ctx := context.Background()
	store, err := account.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	create := func(label string) account.Account {
		t.Helper()
		item, err := store.Create(ctx, account.CreateInput{
			ConsumerID: "dayushijie", Platform: "wechat", Product: "videos", Label: label,
		})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		return item
	}
	success := create("success")
	needsHuman := create("human")
	failed := create("failed")
	errored := create("errored")
	pending := create("pending")
	for _, item := range []*account.Account{&success, &needsHuman, &failed, &errored} {
		item.Status = account.StatusActive
		if _, err := store.Update(ctx, *item); err != nil {
			t.Fatalf("activate %s: %v", item.ID, err)
		}
	}

	workflow := &checkWorkflow{
		outcomes: map[string]rpaflow.Result{
			success.ID:    {Status: rpaflow.StatusSucceeded},
			needsHuman.ID: {Status: rpaflow.StatusNeedsHuman, Human: &human.Request{Kind: human.KindQRCode}},
			failed.ID:     {Status: rpaflow.StatusFailed},
		},
		errs: map[string]error{errored.ID: errors.New("check failed")},
	}
	eng, err := engine.New(engine.Options{Workflows: []rpaflow.Workflow{workflow}})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	fixed := time.Date(2026, 12, 30, 1, 2, 3, 0, time.UTC)
	keeper, err := New(Options{
		Store: store, Engine: eng, Workflow: "test.check", Now: func() time.Time { return fixed },
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	results, err := keeper.RunOnce(ctx)
	if err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if len(results) != 4 {
		t.Fatalf("results = %d, want 4 active accounts", len(results))
	}

	gotSuccess, _ := store.Get(ctx, success.ID)
	if gotSuccess.Status != account.StatusActive || gotSuccess.LastVerifiedAt == nil || !gotSuccess.LastVerifiedAt.Equal(fixed) ||
		gotSuccess.LastCheckAt == nil || gotSuccess.FailureReason != "" {
		t.Fatalf("success account = %+v", gotSuccess)
	}
	gotHuman, _ := store.Get(ctx, needsHuman.ID)
	if gotHuman.Status != account.StatusReauthRequired || gotHuman.ReauthRequiredAt == nil || gotHuman.FailureReason != FailureLoginRequired {
		t.Fatalf("needs-human account = %+v", gotHuman)
	}
	gotFailed, _ := store.Get(ctx, failed.ID)
	if gotFailed.Status != account.StatusActive || gotFailed.FailureReason != FailureCheckFailed {
		t.Fatalf("failed account = %+v", gotFailed)
	}
	gotErrored, _ := store.Get(ctx, errored.ID)
	if gotErrored.Status != account.StatusActive || gotErrored.FailureReason != FailureCheckError {
		t.Fatalf("errored account = %+v", gotErrored)
	}
	gotPending, _ := store.Get(ctx, pending.ID)
	if gotPending.Status != account.StatusPendingLogin || gotPending.LastCheckAt != nil {
		t.Fatalf("pending account was checked: %+v", gotPending)
	}
}

func TestKeeperRunLoop(t *testing.T) {
	store, err := account.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	item, err := store.Create(ctx, account.CreateInput{ConsumerID: "c", Platform: "p", Product: "x"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	item.Status = account.StatusActive
	if _, err := store.Update(ctx, item); err != nil {
		t.Fatalf("activate: %v", err)
	}
	workflow := &checkWorkflow{}
	eng, err := engine.New(engine.Options{Workflows: []rpaflow.Workflow{workflow}})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	results := make(chan []CheckResult, 8)
	keeper, err := New(Options{
		Store: store, Engine: eng, Workflow: "test.check",
		Interval: 20 * time.Millisecond,
		OnResults: func(got []CheckResult) {
			results <- got
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	runCtx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- keeper.Run(runCtx) }()
	for i := 0; i < 2; i++ {
		select {
		case got := <-results:
			if len(got) != 1 || !got[0].Verified {
				t.Fatalf("results = %+v", got)
			}
		case <-time.After(3 * time.Second):
			cancel()
			t.Fatal("timed out waiting for keeper cycles")
		}
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run error = %v", err)
	}
	if workflow.calls.Load() < 2 {
		t.Fatalf("workflow calls = %d", workflow.calls.Load())
	}

	zeroInterval, err := New(Options{Store: store, Engine: eng, Workflow: "test.check"})
	if err != nil {
		t.Fatalf("New zero interval: %v", err)
	}
	if err := zeroInterval.Run(context.Background()); !errors.Is(err, ErrInvalidKeeper) {
		t.Fatalf("Run zero interval error = %v", err)
	}
}

func TestKeeperBackoffAlertsAndNextCheck(t *testing.T) {
	store, err := account.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	item, err := store.Create(ctx, account.CreateInput{ConsumerID: "c", Platform: "p", Product: "x"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	item.Status = account.StatusActive
	if _, err := store.Update(ctx, item); err != nil {
		t.Fatalf("activate: %v", err)
	}
	wf := &checkWorkflow{outcomes: map[string]rpaflow.Result{
		item.ID: {Status: rpaflow.StatusFailed},
	}}
	eng, err := engine.New(engine.Options{Workflows: []rpaflow.Workflow{wf}})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	var current = time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	var alerts []Alert
	keeper, err := New(Options{
		Store: store, Engine: eng, Workflow: "test.check",
		Now:      func() time.Time { return current },
		Interval: 10 * time.Minute, MaxBackoff: time.Hour, AlertAfter: 2,
		OnAlert: func(alert Alert) { alerts = append(alerts, alert) },
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := keeper.RunOnce(ctx); err != nil {
		t.Fatalf("first RunOnce: %v", err)
	}
	got, _ := store.Get(ctx, item.ID)
	if got.CheckFailures != 1 || got.NextCheckAt == nil || !got.NextCheckAt.Equal(current.Add(10*time.Minute)) || len(alerts) != 0 {
		t.Fatalf("after first failure = %+v alerts=%+v", got, alerts)
	}
	current = current.Add(5 * time.Minute)
	results, err := keeper.RunOnce(ctx)
	if err != nil || len(results) != 0 {
		t.Fatalf("backoff RunOnce = %+v, %v", results, err)
	}
	current = current.Add(5 * time.Minute)
	if _, err := keeper.RunOnce(ctx); err != nil {
		t.Fatalf("due RunOnce: %v", err)
	}
	got, _ = store.Get(ctx, item.ID)
	if got.CheckFailures != 2 || len(alerts) != 1 || alerts[0].Kind != AlertCheckFailures || alerts[0].Failures != 2 {
		t.Fatalf("after threshold = %+v alerts=%+v", got, alerts)
	}
	if got.NextCheckAt == nil || !got.NextCheckAt.Equal(current.Add(20*time.Minute)) {
		t.Fatalf("backoff next check = %+v", got)
	}

	// NeedsHuman immediately marks reauth and emits a login alert.
	reauthItem, err := store.Create(ctx, account.CreateInput{ConsumerID: "c", Platform: "p", Product: "x"})
	if err != nil {
		t.Fatalf("create reauth: %v", err)
	}
	reauth := &checkWorkflow{outcomes: map[string]rpaflow.Result{
		reauthItem.ID: {Status: rpaflow.StatusNeedsHuman},
	}}
	reauthEng, err := engine.New(engine.Options{Workflows: []rpaflow.Workflow{reauth}})
	if err != nil {
		t.Fatalf("reauth engine: %v", err)
	}
	reauthItem.Status = account.StatusActive
	if _, err := store.Update(ctx, reauthItem); err != nil {
		t.Fatalf("activate reauth: %v", err)
	}
	reauthKeeper, err := New(Options{Store: store, Engine: reauthEng, Workflow: "test.check", Now: func() time.Time { return current },
		OnAlert: func(alert Alert) { alerts = append(alerts, alert) }})
	if err != nil {
		t.Fatalf("reauth keeper: %v", err)
	}
	if _, err := reauthKeeper.RunOnce(ctx); err != nil {
		t.Fatalf("reauth RunOnce: %v", err)
	}
	gotReauth, _ := store.Get(ctx, reauthItem.ID)
	if gotReauth.Status != account.StatusReauthRequired || gotReauth.LastAlertAt == nil ||
		len(alerts) != 2 || alerts[1].Kind != AlertLoginRequired {
		t.Fatalf("reauth = %+v alerts=%+v", gotReauth, alerts)
	}
}

func TestKeeperValidationAndInputError(t *testing.T) {
	store, err := account.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	eng, err := engine.New(engine.Options{Workflows: []rpaflow.Workflow{&checkWorkflow{}}})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	if _, err := New(Options{}); !errors.Is(err, ErrInvalidKeeper) {
		t.Fatalf("empty options error = %v", err)
	}
	if _, err := New(Options{Store: store, Engine: eng}); !errors.Is(err, ErrInvalidKeeper) {
		t.Fatalf("missing workflow error = %v", err)
	}
	if _, err := New(Options{Store: store, Workflow: "test.check"}); !errors.Is(err, ErrInvalidKeeper) {
		t.Fatalf("missing engine error = %v", err)
	}

	item, err := store.Create(ctx, account.CreateInput{ConsumerID: "c", Platform: "p", Product: "x"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	item.Status = account.StatusActive
	if _, err := store.Update(ctx, item); err != nil {
		t.Fatalf("activate: %v", err)
	}
	keeper, err := New(Options{
		Store: store, Engine: eng, Workflow: "test.check",
		Input: func(account.Account) (json.RawMessage, error) {
			return nil, errors.New("bad input")
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	results, err := keeper.RunOnce(ctx)
	if err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if len(results) != 1 || results[0].Err == nil {
		t.Fatalf("input-error results = %+v", results)
	}
	updated, _ := store.Get(ctx, item.ID)
	if updated.Status != account.StatusActive || updated.FailureReason != FailureInvalidInput {
		t.Fatalf("input-error account = %+v", updated)
	}
}
