// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: engine/engine_test
// +----------------------------------------------------------------------
package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/darkerjoe/lionrpa/channel"
	"github.com/darkerjoe/lionrpa/channeltest"
	"github.com/darkerjoe/lionrpa/engine"
	"github.com/darkerjoe/lionrpa/human"
	"github.com/darkerjoe/lionrpa/workflow"
)

type crossChannelWorkflow struct{}

func (crossChannelWorkflow) Name() string        { return "example.cross-channel" }
func (crossChannelWorkflow) Version() string     { return "0.1.0" }
func (crossChannelWorkflow) Description() string { return "fake cross-channel workflow" }
func (crossChannelWorkflow) Maturity() workflow.Maturity {
	return workflow.MaturityExperimental
}
func (crossChannelWorkflow) Risk() workflow.Risk {
	return workflow.Risk{Level: workflow.RiskLow, Capabilities: []string{"desktop.gui", "app.android", "web.dom"}}
}
func (crossChannelWorkflow) InputSchema() json.RawMessage {
	return json.RawMessage(`{"type":"object"}`)
}

func (crossChannelWorkflow) Run(ctx context.Context, env workflow.Environment, _ json.RawMessage) (workflow.Result, error) {
	desktop, err := env.Open(ctx, "desktop", channel.OpenOptions{Target: "desktop-app", Profile: "desktop-profile"})
	if err != nil {
		return workflow.Result{Status: workflow.StatusFailed}, err
	}
	if _, err := desktop.Execute(ctx, channel.Action{Name: "export", Params: json.RawMessage(`{"format":"csv"}`)}); err != nil {
		return workflow.Result{Status: workflow.StatusFailed}, err
	}

	app, err := env.Open(ctx, "app", channel.OpenOptions{Target: "phone-1"})
	if err != nil {
		return workflow.Result{Status: workflow.StatusFailed}, err
	}
	if _, err := app.Execute(ctx, channel.Action{Name: "upload", Params: json.RawMessage(`{"file":"export.csv"}`)}); err != nil {
		return workflow.Result{Status: workflow.StatusFailed}, err
	}

	web, err := env.Open(ctx, "web", channel.OpenOptions{Target: "https://example.test"})
	if err != nil {
		return workflow.Result{Status: workflow.StatusFailed}, err
	}
	observation, err := web.Observe(ctx, channel.Query{Name: "verify", Params: json.RawMessage(`{"id":"order-1"}`)})
	if err != nil {
		return workflow.Result{Status: workflow.StatusFailed}, err
	}
	return workflow.Result{Status: workflow.StatusSucceeded, Output: observation.Data}, nil
}

type missingChannelWorkflow struct {
	crossChannelWorkflow
}

func (missingChannelWorkflow) Name() string { return "example.missing-channel" }
func (missingChannelWorkflow) Run(ctx context.Context, env workflow.Environment, _ json.RawMessage) (workflow.Result, error) {
	_, err := env.Open(ctx, "missing", channel.OpenOptions{})
	return workflow.Result{Status: workflow.StatusFailed}, err
}

type invalidWorkflow struct {
	crossChannelWorkflow
}

func (invalidWorkflow) Name() string { return "example.invalid" }
func (invalidWorkflow) InputSchema() json.RawMessage {
	return json.RawMessage(`{broken`)
}

var errWorkflowFailed = errors.New("test workflow failed")

type failingWorkflow struct {
	crossChannelWorkflow
}

func (failingWorkflow) Name() string { return "example.failing" }
func (failingWorkflow) Run(ctx context.Context, env workflow.Environment, _ json.RawMessage) (workflow.Result, error) {
	desktop, err := env.Open(ctx, "desktop", channel.OpenOptions{})
	if err != nil {
		return workflow.Result{Status: workflow.StatusFailed}, err
	}
	if _, err := desktop.Execute(ctx, channel.Action{Name: "fail"}); err != nil {
		return workflow.Result{Status: workflow.StatusFailed}, err
	}
	return workflow.Result{Status: workflow.StatusFailed}, errWorkflowFailed
}

type humanWorkflow struct {
	crossChannelWorkflow
}

func (humanWorkflow) Name() string { return "example.human" }
func (w humanWorkflow) Run(ctx context.Context, env workflow.Environment, _ json.RawMessage) (workflow.Result, error) {
	_, err := env.Human().Request(ctx, human.Request{Kind: human.KindConfirmation, Prompt: "approve"})
	if err != nil {
		return workflow.Result{Status: workflow.StatusFailed}, err
	}
	return workflow.Result{Status: workflow.StatusSucceeded, Output: json.RawMessage(`{"approved":true}`)}, nil
}

type testHuman struct {
	calls int
}

func (h *testHuman) Request(context.Context, human.Request) (human.Response, error) {
	h.calls++
	return human.Response{Values: map[string]string{"decision": "approved"}}, nil
}

func newFakeEngine(t *testing.T, workflows ...workflow.Workflow) (*engine.Engine, *channeltest.Channel, *channeltest.Channel, *channeltest.Channel) {
	t.Helper()
	desktop := channeltest.NewChannel("desktop", channel.KindDesktop, "desktop.gui")
	app := channeltest.NewChannel("app", channel.KindApp, "app.android")
	web := channeltest.NewChannel("web", channel.KindWeb, "web.dom")
	eng, err := engine.New(engine.Options{
		Channels:  []channel.Channel{desktop, app, web},
		Workflows: workflows,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return eng, desktop, app, web
}

func TestCrossChannelWorkflowUsesFakeDesktopAppAndWeb(t *testing.T) {
	eng, desktop, app, web := newFakeEngine(t, crossChannelWorkflow{})

	result, err := eng.Run(context.Background(), "example.cross-channel", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Status != workflow.StatusSucceeded {
		t.Fatalf("status = %q, want succeeded", result.Status)
	}
	if len(desktop.Calls()) != 1 || desktop.Calls()[0].Operation != "execute" || desktop.Calls()[0].Name != "export" {
		t.Fatalf("desktop calls = %#v", desktop.Calls())
	}
	if len(app.Calls()) != 1 || app.Calls()[0].Name != "upload" {
		t.Fatalf("app calls = %#v", app.Calls())
	}
	if len(web.Calls()) != 1 || web.Calls()[0].Operation != "observe" || web.Calls()[0].Name != "verify" {
		t.Fatalf("web calls = %#v", web.Calls())
	}
	if desktop.OpenCount() != 1 || desktop.ClosedCount() != 1 {
		t.Fatalf("desktop sessions open/closed = %d/%d", desktop.OpenCount(), desktop.ClosedCount())
	}
	if app.OpenCount() != 1 || app.ClosedCount() != 1 {
		t.Fatalf("app sessions open/closed = %d/%d", app.OpenCount(), app.ClosedCount())
	}
	if web.OpenCount() != 1 || web.ClosedCount() != 1 {
		t.Fatalf("web sessions open/closed = %d/%d", web.OpenCount(), web.ClosedCount())
	}
}

func TestUnknownChannelIsReported(t *testing.T) {
	eng, _, _, _ := newFakeEngine(t, missingChannelWorkflow{})
	_, err := eng.Run(context.Background(), "example.missing-channel", nil)
	if !errors.Is(err, channel.ErrChannelNotFound) {
		t.Fatalf("Run error = %v, want channel.ErrChannelNotFound", err)
	}
}

func TestHumanHandlerIsPassedToWorkflow(t *testing.T) {
	handler := &testHuman{}
	desktop := channeltest.NewChannel("desktop", channel.KindDesktop)
	app := channeltest.NewChannel("app", channel.KindApp)
	web := channeltest.NewChannel("web", channel.KindWeb)
	eng, err := engine.New(engine.Options{
		Channels:  []channel.Channel{desktop, app, web},
		Workflows: []workflow.Workflow{humanWorkflow{}},
		Human:     handler,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	result, err := eng.Run(context.Background(), "example.human", nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Status != workflow.StatusSucceeded || handler.calls != 1 {
		t.Fatalf("status = %q, human calls = %d", result.Status, handler.calls)
	}
}

func TestMissingHumanHandlerReturnsUnavailable(t *testing.T) {
	desktop := channeltest.NewChannel("desktop", channel.KindDesktop)
	app := channeltest.NewChannel("app", channel.KindApp)
	web := channeltest.NewChannel("web", channel.KindWeb)
	eng, err := engine.New(engine.Options{
		Channels:  []channel.Channel{desktop, app, web},
		Workflows: []workflow.Workflow{humanWorkflow{}},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	_, err = eng.Run(context.Background(), "example.human", nil)
	if !errors.Is(err, human.ErrUnavailable) {
		t.Fatalf("Run error = %v, want human.ErrUnavailable", err)
	}
}

func TestDuplicateChannelIsRejected(t *testing.T) {
	first := channeltest.NewChannel("desktop", channel.KindDesktop)
	second := channeltest.NewChannel("desktop", channel.KindApp)
	_, err := engine.New(engine.Options{Channels: []channel.Channel{first, second}})
	if !errors.Is(err, engine.ErrChannelExists) {
		t.Fatalf("New error = %v, want ErrChannelExists", err)
	}
}

func TestUnknownWorkflowIsReported(t *testing.T) {
	eng, _, _, _ := newFakeEngine(t)
	_, err := eng.Run(context.Background(), "missing", nil)
	if !errors.Is(err, workflow.ErrWorkflowNotFound) {
		t.Fatalf("Run error = %v, want workflow.ErrWorkflowNotFound", err)
	}
}

func TestNewRejectsInvalidChannels(t *testing.T) {
	cases := [][]channel.Channel{
		{nil},
		{channeltest.NewChannel("", channel.KindWeb)},
		{channeltest.NewChannel("web", "")},
	}
	for _, channels := range cases {
		if _, err := engine.New(engine.Options{Channels: channels}); !errors.Is(err, engine.ErrInvalidEngine) {
			t.Fatalf("New(%#v) error = %v, want ErrInvalidEngine", channels, err)
		}
	}
}

func TestNewRejectsInvalidWorkflow(t *testing.T) {
	bad := invalidWorkflow{}
	_, err := engine.New(engine.Options{Workflows: []workflow.Workflow{bad}})
	if !errors.Is(err, engine.ErrInvalidEngine) || !errors.Is(err, workflow.ErrInvalidWorkflow) {
		t.Fatalf("New error = %v, want ErrInvalidEngine and workflow.ErrInvalidWorkflow", err)
	}
}

func TestNilEngineRunIsRejected(t *testing.T) {
	var eng *engine.Engine
	_, err := eng.Run(context.Background(), "anything", nil)
	if !errors.Is(err, engine.ErrInvalidEngine) {
		t.Fatalf("Run error = %v, want ErrInvalidEngine", err)
	}
}

func TestNilContextUsesBackground(t *testing.T) {
	eng, _, app, web := newFakeEngine(t, crossChannelWorkflow{})
	if _, err := eng.Run(nil, "example.cross-channel", nil); err != nil {
		t.Fatalf("Run with nil context: %v", err)
	}
	if app.OpenCount() != 1 || web.OpenCount() != 1 {
		t.Fatal("workflow did not run with a background context")
	}
}

func TestSessionsAreClosedWhenWorkflowFails(t *testing.T) {
	eng, desktop, app, web := newFakeEngine(t, failingWorkflow{})
	_, err := eng.Run(context.Background(), "example.failing", nil)
	if !errors.Is(err, errWorkflowFailed) {
		t.Fatalf("Run error = %v, want errWorkflowFailed", err)
	}
	if desktop.OpenCount() != 1 || desktop.ClosedCount() != 1 {
		t.Fatalf("desktop sessions open/closed = %d/%d", desktop.OpenCount(), desktop.ClosedCount())
	}
	if app.OpenCount() != 0 || web.OpenCount() != 0 {
		t.Fatalf("unexpected sessions: app=%d web=%d", app.OpenCount(), web.OpenCount())
	}
}
