// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: engine/engine
// +----------------------------------------------------------------------
// Package engine executes workflows through the channel-neutral SPI.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/darkerjoe/lionrpa/channel"
	"github.com/darkerjoe/lionrpa/human"
	"github.com/darkerjoe/lionrpa/workflow"
)

// Options configures an Engine. The registries are populated once at startup;
// the engine does not discover channels or workflows through init.
type Options struct {
	Channels  []channel.Channel
	Workflows []workflow.Workflow
	Human     human.Handler
}

// Engine owns an immutable channel/workflow registry and runs workflows.
type Engine struct {
	channels  map[string]channel.Channel
	workflows *workflow.Registry
	human     human.Handler
}

var (
	// ErrInvalidEngine reports an invalid engine option or registration.
	ErrInvalidEngine = errors.New("rpa: invalid engine")
	// ErrChannelExists reports a duplicate channel name.
	ErrChannelExists = errors.New("rpa: channel already registered")
)

// New validates and indexes the configured channels and workflows.
func New(opts Options) (*Engine, error) {
	if opts.Human == nil {
		opts.Human = human.Unavailable()
	}
	channels := make(map[string]channel.Channel, len(opts.Channels))
	for _, ch := range opts.Channels {
		if ch == nil {
			return nil, fmt.Errorf("%w: nil channel", ErrInvalidEngine)
		}
		desc := ch.Descriptor()
		if desc.Name == "" || desc.Kind == "" {
			return nil, fmt.Errorf("%w: channel descriptor requires name and kind", ErrInvalidEngine)
		}
		if _, exists := channels[desc.Name]; exists {
			return nil, fmt.Errorf("%w: %s", ErrChannelExists, desc.Name)
		}
		channels[desc.Name] = ch
	}
	registry := workflow.NewRegistry()
	for _, w := range opts.Workflows {
		if err := registry.Register(w); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidEngine, err)
		}
	}
	return &Engine{channels: channels, workflows: registry, human: opts.Human}, nil
}

// Run looks up the named workflow, provides it an environment, and closes all
// sessions opened through that environment before returning.
func (e *Engine) Run(ctx context.Context, name string, input json.RawMessage) (workflow.Result, error) {
	if e == nil {
		return workflow.Result{}, ErrInvalidEngine
	}
	if ctx == nil {
		ctx = context.Background()
	}
	w, err := e.workflows.Lookup(name)
	if err != nil {
		return workflow.Result{}, err
	}
	env := &runEnvironment{engine: e}
	result, runErr := w.Run(ctx, env, input)
	closeErr := env.closeAll()
	if runErr != nil {
		return result, errors.Join(runErr, closeErr)
	}
	if closeErr != nil {
		return result, closeErr
	}
	return result, nil
}

type runEnvironment struct {
	engine   *Engine
	mu       sync.Mutex
	sessions []channel.Session
}

func (e *runEnvironment) Open(ctx context.Context, channelName string, options channel.OpenOptions) (channel.Session, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ch, ok := e.engine.channels[channelName]
	if !ok {
		return nil, fmt.Errorf("%w: %s", channel.ErrChannelNotFound, channelName)
	}
	session, err := ch.Open(ctx, options)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, fmt.Errorf("%w: channel %s returned nil session", channel.ErrInvalidChannel, channelName)
	}
	e.mu.Lock()
	e.sessions = append(e.sessions, session)
	e.mu.Unlock()
	return session, nil
}

func (e *runEnvironment) Human() human.Handler {
	return e.engine.human
}

func (e *runEnvironment) closeAll() error {
	e.mu.Lock()
	sessions := e.sessions
	e.sessions = nil
	e.mu.Unlock()
	var errs []error
	for i := len(sessions) - 1; i >= 0; i-- {
		if err := sessions[i].Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
