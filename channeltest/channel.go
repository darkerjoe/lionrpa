// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: channeltest/channel
// +----------------------------------------------------------------------
// Package channeltest provides deterministic fake channels for core tests.
// It is test support, not a production execution channel.
package channeltest

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/darkerjoe/lionrpa/channel"
)

// Call records one action or observation made through a fake session.
type Call struct {
	SessionID string
	Operation string
	Name      string
	Params    json.RawMessage
}

// Channel is an in-memory Channel implementation that records calls.
type Channel struct {
	descriptor channel.Descriptor

	mu          sync.Mutex
	nextID      int
	openCount   int
	closedCount int
	calls       []Call
}

// NewChannel creates a fake channel with a descriptor.
func NewChannel(name string, kind channel.Kind, capabilities ...channel.Capability) *Channel {
	caps := append([]channel.Capability(nil), capabilities...)
	return &Channel{descriptor: channel.Descriptor{Name: name, Kind: kind, Capabilities: caps}}
}

// Descriptor returns the channel descriptor.
func (c *Channel) Descriptor() channel.Descriptor {
	c.mu.Lock()
	defer c.mu.Unlock()
	desc := c.descriptor
	desc.Capabilities = append([]channel.Capability(nil), desc.Capabilities...)
	return desc
}

// Open creates a fake session.
func (c *Channel) Open(ctx context.Context, options channel.OpenOptions) (channel.Session, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.nextID++
	id := fmt.Sprintf("%s-%d", c.descriptor.Name, c.nextID)
	c.openCount++
	c.mu.Unlock()
	return &Session{channel: c, id: id, target: options.Target, profile: options.Profile}, nil
}

// Calls returns a copy of the recorded execute/observe calls.
func (c *Channel) Calls() []Call {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Call, 0, len(c.calls))
	for _, call := range c.calls {
		out = append(out, Call{
			SessionID: call.SessionID,
			Operation: call.Operation,
			Name:      call.Name,
			Params:    append(json.RawMessage(nil), call.Params...),
		})
	}
	return out
}

// OpenCount returns the total number of sessions opened.
func (c *Channel) OpenCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.openCount
}

// ClosedCount returns the total number of sessions closed.
func (c *Channel) ClosedCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closedCount
}

// Session is a fake leased channel session.
type Session struct {
	channel *Channel
	id      string
	target  string
	profile string

	mu     sync.Mutex
	closed bool
}

// ID returns the session ID.
func (s *Session) ID() string { return s.id }

// Execute records an action and returns a deterministic observation.
func (s *Session) Execute(ctx context.Context, action channel.Action) (channel.Observation, error) {
	if action.Name == "" {
		return channel.Observation{}, channel.ErrInvalidAction
	}
	return s.record(ctx, "execute", action.Name, action.Params)
}

// Observe records a query and returns a deterministic observation.
func (s *Session) Observe(ctx context.Context, query channel.Query) (channel.Observation, error) {
	if query.Name == "" {
		return channel.Observation{}, channel.ErrInvalidAction
	}
	return s.record(ctx, "observe", query.Name, query.Params)
}

func (s *Session) record(ctx context.Context, operation, name string, params json.RawMessage) (channel.Observation, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return channel.Observation{}, err
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return channel.Observation{}, channel.ErrSessionClosed
	}
	s.mu.Unlock()

	s.channel.mu.Lock()
	s.channel.calls = append(s.channel.calls, Call{
		SessionID: s.id,
		Operation: operation,
		Name:      name,
		Params:    append(json.RawMessage(nil), params...),
	})
	desc := s.channel.descriptor
	s.channel.mu.Unlock()

	payload, err := json.Marshal(map[string]any{
		"channel":   desc.Name,
		"kind":      desc.Kind,
		"session":   s.id,
		"target":    s.target,
		"profile":   s.profile,
		"operation": operation,
		"name":      name,
		"params":    params,
	})
	if err != nil {
		return channel.Observation{}, err
	}
	return channel.Observation{Data: payload}, nil
}

// Close releases the fake session. Close is idempotent.
func (s *Session) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()

	s.channel.mu.Lock()
	s.channel.closedCount++
	s.channel.mu.Unlock()
	return nil
}
