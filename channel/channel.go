// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: channel/channel
// +----------------------------------------------------------------------
// Package channel defines the channel-neutral SPI used by the RPA core.
//
// A channel is an execution transport: Web (browser), Desktop (GUI), or APP
// (mobile). Platform-specific business flows belong to workflow packages and
// must not be embedded in this package.
package channel

import (
	"context"
	"encoding/json"
	"errors"
)

// Kind identifies the execution channel type.
type Kind string

const (
	// KindWeb is a Web browser channel.
	KindWeb Kind = "web"
	// KindDesktop is a desktop GUI channel.
	KindDesktop Kind = "desktop"
	// KindApp is a mobile application channel.
	KindApp Kind = "app"
)

// Capability is a declared channel capability, such as "browser.dom",
// "desktop.uia", or "app.android".
type Capability string

// Descriptor describes one channel instance.
type Descriptor struct {
	Name         string
	Kind         Kind
	Capabilities []Capability
}

// OpenOptions carries channel-neutral session selection hints. Adapters map
// target/account/profile/labels to their own concrete resources.
//
// AccountID identifies an execution account registered with the RPA runtime.
// Production workflows use AccountID, not a raw browser Profile. Profile is
// retained for low-level channel use and compatibility.
type OpenOptions struct {
	Target    string
	AccountID string
	Profile   string
	Labels    map[string]string
}

// Action is a channel-specific command deliberately kept opaque to the core.
// Name and params are interpreted by the adapter that declared the capability.
type Action struct {
	Name   string
	Params json.RawMessage
}

// Query is a channel-specific observation request.
type Query struct {
	Name   string
	Params json.RawMessage
}

// Evidence is a reference to an artifact produced by an action or observation.
// The core only transports references; storage is owned by the runtime.
type Evidence struct {
	Kind      string
	URI       string
	MediaType string
	Summary   string
}

// Observation is the result of an action or query.
type Observation struct {
	Data     json.RawMessage
	Evidence []Evidence
}

// Channel is one execution transport available to the RPA core.
type Channel interface {
	// Descriptor returns the stable channel identity and declared capabilities.
	Descriptor() Descriptor
	// Open leases a session for the target/profile hints in options.
	Open(ctx context.Context, options OpenOptions) (Session, error)
}

// Session is one leased execution session on a channel. Implementations must
// make Close idempotent and must respect ctx cancellation on Execute/Observe.
type Session interface {
	// ID returns the session identifier for logs and evidence.
	ID() string
	// Execute runs one channel-specific action.
	Execute(ctx context.Context, action Action) (Observation, error)
	// Observe performs one channel-specific observation.
	Observe(ctx context.Context, query Query) (Observation, error)
	// Close releases the session; it must be idempotent.
	Close() error
}

var (
	// ErrInvalidChannel reports an invalid channel name or descriptor.
	ErrInvalidChannel = errors.New("rpa: invalid channel")
	// ErrChannelNotFound reports that a workflow requested an unknown channel.
	ErrChannelNotFound = errors.New("rpa: channel not found")
	// ErrSessionClosed reports an operation on a closed session.
	ErrSessionClosed = errors.New("rpa: session closed")
	// ErrInvalidAction reports an invalid action or query.
	ErrInvalidAction = errors.New("rpa: invalid action")
)
