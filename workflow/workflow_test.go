// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: workflow/workflow_test
// +----------------------------------------------------------------------
package workflow_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/darkerjoe/lionrpa/workflow"
)

type stubWorkflow struct {
	name      string
	mature    workflow.Maturity
	riskLevel workflow.RiskLevel
	schema    json.RawMessage
}

func (w stubWorkflow) Name() string        { return w.name }
func (w stubWorkflow) Version() string     { return "0.1.0" }
func (w stubWorkflow) Description() string { return "test workflow" }
func (w stubWorkflow) Maturity() workflow.Maturity {
	if w.mature == "" {
		return workflow.MaturityExperimental
	}
	return w.mature
}
func (w stubWorkflow) Risk() workflow.Risk {
	level := w.riskLevel
	if level == "" {
		level = workflow.RiskLow
	}
	return workflow.Risk{Level: level}
}
func (w stubWorkflow) InputSchema() json.RawMessage {
	if w.schema == nil {
		return json.RawMessage(`{"type":"object"}`)
	}
	return w.schema
}
func (w stubWorkflow) Run(context.Context, workflow.Environment, json.RawMessage) (workflow.Result, error) {
	return workflow.Result{Status: workflow.StatusSucceeded}, nil
}

func TestRegistryLookupAndDuplicate(t *testing.T) {
	registry := workflow.NewRegistry()
	if err := registry.Register(stubWorkflow{name: "example.one"}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	got, err := registry.Lookup("example.one")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if got.Name() != "example.one" {
		t.Fatalf("lookup name = %q", got.Name())
	}
	if err := registry.Register(stubWorkflow{name: "example.one"}); !errors.Is(err, workflow.ErrWorkflowExists) {
		t.Fatalf("duplicate Register error = %v, want ErrWorkflowExists", err)
	}
}

func TestRegistryRejectsInvalidMetadata(t *testing.T) {
	registry := workflow.NewRegistry()
	cases := []workflow.Workflow{
		stubWorkflow{name: ""},
		stubWorkflow{name: "example.bad-schema", schema: json.RawMessage(`{broken`)},
		stubWorkflow{name: "example.bad-maturity", mature: "unknown"},
		stubWorkflow{name: "example.bad-risk", riskLevel: "unknown"},
	}
	for _, candidate := range cases {
		if err := registry.Register(candidate); !errors.Is(err, workflow.ErrInvalidWorkflow) {
			t.Fatalf("Register(%q) error = %v, want ErrInvalidWorkflow", candidate.Name(), err)
		}
	}
}

func TestRegistryNamesAndMisses(t *testing.T) {
	registry := workflow.NewRegistry()
	if names := registry.Names(); len(names) != 0 {
		t.Fatalf("initial names = %#v", names)
	}
	if _, err := registry.Lookup("missing"); !errors.Is(err, workflow.ErrWorkflowNotFound) {
		t.Fatalf("Lookup missing error = %v", err)
	}
	for _, name := range []string{"example.one", "example.two"} {
		if err := registry.Register(stubWorkflow{name: name}); err != nil {
			t.Fatalf("Register(%q): %v", name, err)
		}
	}
	if names := registry.Names(); len(names) != 2 {
		t.Fatalf("names = %#v", names)
	}

	var nilRegistry *workflow.Registry
	if _, err := nilRegistry.Lookup("example.one"); !errors.Is(err, workflow.ErrWorkflowNotFound) {
		t.Fatalf("nil Lookup error = %v", err)
	}
	if names := nilRegistry.Names(); names != nil {
		t.Fatalf("nil Names = %#v", names)
	}
	if err := nilRegistry.Register(stubWorkflow{name: "example.three"}); !errors.Is(err, workflow.ErrInvalidWorkflow) {
		t.Fatalf("nil Register error = %v", err)
	}
}

func TestRegistryRejectsNilWorkflow(t *testing.T) {
	registry := workflow.NewRegistry()
	if err := registry.Register(nil); !errors.Is(err, workflow.ErrInvalidWorkflow) {
		t.Fatalf("Register(nil) error = %v", err)
	}
	var typedNil *stubWorkflow
	if err := registry.Register(typedNil); !errors.Is(err, workflow.ErrInvalidWorkflow) {
		t.Fatalf("Register(typed nil) error = %v", err)
	}
}

func TestZeroValueRegistry(t *testing.T) {
	registry := &workflow.Registry{}
	if err := registry.Register(stubWorkflow{name: "example.zero"}); err != nil {
		t.Fatalf("Register on zero registry: %v", err)
	}
	if got, err := registry.Lookup("example.zero"); err != nil || got.Name() != "example.zero" {
		t.Fatalf("Lookup on zero registry = %v, %v", got, err)
	}
}
