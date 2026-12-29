// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: workflow/workflow
// +----------------------------------------------------------------------
// Package workflow defines the RPA workflow contract, metadata, and registry.
package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sync"

	"github.com/darkerjoe/lionrpa/channel"
	"github.com/darkerjoe/lionrpa/human"
)

// Status is the terminal or escalation status of one workflow run.
type Status string

const (
	StatusSucceeded  Status = "succeeded"
	StatusFailed     Status = "failed"
	StatusRetryable  Status = "retryable"
	StatusNeedsHuman Status = "needs_human"
	StatusCancelled  Status = "cancelled"
)

// RiskLevel is the declared risk level of a workflow.
type RiskLevel string

const (
	RiskLow    RiskLevel = "low"
	RiskMedium RiskLevel = "medium"
	RiskHigh   RiskLevel = "high"
)

// Risk is a workflow's declared risk and required capabilities.
type Risk struct {
	Level        RiskLevel
	Capabilities []string
	Description  string
}

// Maturity declares the workflow's release maturity.
type Maturity string

const (
	MaturityExperimental Maturity = "experimental"
	MaturityStable       Maturity = "stable"
	MaturityDeprecated   Maturity = "deprecated"
)

// Result is the normalized result of a workflow run.
type Result struct {
	Status Status
	Output json.RawMessage
	Human  *human.Request
}

// Environment exposes channel sessions and human interaction to one workflow
// run. Sessions opened through Open are tracked by the engine and closed when
// the run returns.
type Environment interface {
	// Open obtains a session from the named channel. The name must match a
	// registered channel descriptor.
	Open(ctx context.Context, channelName string, options channel.OpenOptions) (channel.Session, error)
	// Human returns a non-nil handler. When no external handler is configured
	// it returns human.Unavailable().
	Human() human.Handler
}

// Workflow is a trusted, versioned automation flow. Platform-specific workflows
// are maintained outside this repository.
type Workflow interface {
	Name() string
	Version() string
	Description() string
	Maturity() Maturity
	Risk() Risk
	InputSchema() json.RawMessage
	Run(ctx context.Context, env Environment, input json.RawMessage) (Result, error)
}

// Registry is an explicit, concurrency-safe workflow registry. It never
// registers workflows through init.
type Registry struct {
	mu        sync.RWMutex
	workflows map[string]Workflow
}

// NewRegistry creates an empty Registry.
func NewRegistry() *Registry {
	return &Registry{workflows: make(map[string]Workflow)}
}

var (
	// ErrInvalidWorkflow reports incomplete or invalid workflow metadata.
	ErrInvalidWorkflow = errors.New("rpa: invalid workflow")
	// ErrWorkflowExists reports a duplicate workflow name.
	ErrWorkflowExists = errors.New("rpa: workflow already registered")
	// ErrWorkflowNotFound reports a lookup for an unknown workflow.
	ErrWorkflowNotFound = errors.New("rpa: workflow not found")
)

// Register adds a workflow. The workflow's name is its stable lookup key.
func (r *Registry) Register(w Workflow) error {
	if r == nil {
		return ErrInvalidWorkflow
	}
	if err := validateWorkflow(w); err != nil {
		return err
	}
	name := w.Name()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.workflows == nil {
		r.workflows = make(map[string]Workflow)
	}
	if _, exists := r.workflows[name]; exists {
		return ErrWorkflowExists
	}
	r.workflows[name] = w
	return nil
}

// Lookup returns a registered workflow by name.
func (r *Registry) Lookup(name string) (Workflow, error) {
	if r == nil {
		return nil, ErrWorkflowNotFound
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	w, ok := r.workflows[name]
	if !ok {
		return nil, ErrWorkflowNotFound
	}
	return w, nil
}

// Names returns the registered workflow names in no guaranteed order.
func (r *Registry) Names() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.workflows))
	for name := range r.workflows {
		names = append(names, name)
	}
	return names
}

func validateWorkflow(w Workflow) error {
	if w == nil {
		return ErrInvalidWorkflow
	}
	value := reflect.ValueOf(w)
	if value.Kind() == reflect.Ptr && value.IsNil() {
		return ErrInvalidWorkflow
	}
	if w.Name() == "" || w.Version() == "" {
		return ErrInvalidWorkflow
	}
	if !validRiskLevel(w.Risk().Level) {
		return ErrInvalidWorkflow
	}
	if !validMaturity(w.Maturity()) {
		return ErrInvalidWorkflow
	}
	if !json.Valid(w.InputSchema()) {
		return ErrInvalidWorkflow
	}
	return nil
}

func validRiskLevel(level RiskLevel) bool {
	switch level {
	case RiskLow, RiskMedium, RiskHigh:
		return true
	default:
		return false
	}
}

func validMaturity(m Maturity) bool {
	switch m {
	case MaturityExperimental, MaturityStable, MaturityDeprecated:
		return true
	default:
		return false
	}
}
