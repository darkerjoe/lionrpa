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
	name   string
	mature workflow.Maturity
	schema json.RawMessage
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
func (w stubWorkflow) Risk() workflow.Risk { return workflow.Risk{Level: workflow.RiskLow} }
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
	}
	for _, candidate := range cases {
		if err := registry.Register(candidate); !errors.Is(err, workflow.ErrInvalidWorkflow) {
			t.Fatalf("Register(%q) error = %v, want ErrInvalidWorkflow", candidate.Name(), err)
		}
	}
}
