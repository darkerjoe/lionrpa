// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: channeltest/channel_test
// +----------------------------------------------------------------------
package channeltest_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/darkerjoe/lionrpa/channel"
	"github.com/darkerjoe/lionrpa/channeltest"
)

func TestChannelRecordsCallsAndCloses(t *testing.T) {
	ch := channeltest.NewChannel("desktop", channel.KindDesktop, "desktop.gui")
	desc := ch.Descriptor()
	if desc.Name != "desktop" || desc.Kind != channel.KindDesktop || len(desc.Capabilities) != 1 {
		t.Fatalf("descriptor = %#v", desc)
	}
	desc.Capabilities[0] = "mutated"
	if ch.Descriptor().Capabilities[0] != "desktop.gui" {
		t.Fatal("descriptor capabilities were not copied")
	}

	session, err := ch.Open(context.Background(), channel.OpenOptions{Target: "desktop-app", Profile: "p1"})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if session.ID() == "" {
		t.Fatal("session ID is empty")
	}
	obs, err := session.Execute(context.Background(), channel.Action{Name: "export", Params: json.RawMessage(`{"format":"csv"}`)})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(obs.Data, &payload); err != nil {
		t.Fatalf("observation is not JSON: %v", err)
	}
	if payload["name"] != "export" || payload["operation"] != "execute" {
		t.Fatalf("observation = %#v", payload)
	}
	if _, err := session.Observe(context.Background(), channel.Query{Name: "state"}); err != nil {
		t.Fatalf("Observe: %v", err)
	}

	calls := ch.Calls()
	if len(calls) != 2 {
		t.Fatalf("calls = %#v", calls)
	}
	if calls[0].Operation != "execute" || calls[0].Name != "export" || calls[1].Operation != "observe" {
		t.Fatalf("calls = %#v", calls)
	}
	if ch.OpenCount() != 1 || ch.ClosedCount() != 0 {
		t.Fatalf("counts open/closed = %d/%d", ch.OpenCount(), ch.ClosedCount())
	}
	if err := session.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if ch.ClosedCount() != 1 {
		t.Fatalf("closed count = %d, want 1", ch.ClosedCount())
	}
	if _, err := session.Execute(context.Background(), channel.Action{Name: "after-close"}); !errors.Is(err, channel.ErrSessionClosed) {
		t.Fatalf("Execute after close error = %v", err)
	}
}

func TestInvalidActionAndCancellation(t *testing.T) {
	ch := channeltest.NewChannel("app", channel.KindApp)
	session, err := ch.Open(context.Background(), channel.OpenOptions{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := session.Execute(context.Background(), channel.Action{}); !errors.Is(err, channel.ErrInvalidAction) {
		t.Fatalf("empty Execute error = %v", err)
	}
	if _, err := session.Observe(context.Background(), channel.Query{}); !errors.Is(err, channel.ErrInvalidAction) {
		t.Fatalf("empty Observe error = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ch.Open(ctx, channel.OpenOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Open canceled error = %v", err)
	}
	if _, err := session.Execute(ctx, channel.Action{Name: "x"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute canceled error = %v", err)
	}
}
