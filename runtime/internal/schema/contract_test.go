package schema_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/schema"
	"github.com/baori-ai/baori/runtime/internal/schema/schematest"
)

func contractFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../../packages/contract"), name)
	if err != nil {
		t.Fatalf("reading the contract file %s: %v", name, err)
	}
	return data
}

func eventSchema(t *testing.T) *schematest.Events {
	t.Helper()
	s, err := schematest.CompileEvents(contractFile(t, "schema/events.json"), contractFile(t, "schema/plan.json"))
	if err != nil {
		t.Fatalf("compiling events.json: %v", err)
	}
	return s
}

// @obligation AC-14
func TestEveryLineOfTheExampleStreamIsValid(t *testing.T) {
	s := eventSchema(t)
	lines := bytes.Split(bytes.TrimSpace(contractFile(t, "examples/refund/events.jsonl")), []byte("\n"))
	if len(lines) < 50 {
		t.Fatalf("got %d lines, the example stream has more than 50", len(lines))
	}
	for i, line := range lines {
		var event any
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("line %d: %v", i+1, err)
		}
		if got := s.Validate(event); len(got) != 0 {
			t.Errorf("line %d: got problems %v, want none", i+1, got)
		}
	}
}

func TestCompileStillRefusesTheClosedRootOfEvents(t *testing.T) {
	_, err := schema.Compile("", contractFile(t, "schema/events.json"), contractFile(t, "schema/plan.json"))
	if err == nil || !strings.Contains(err.Error(), "beside") {
		t.Errorf("got %v, want unevaluatedProperties beside oneOf refused", err)
	}
}

func TestEveryLineOfTheExpiredStreamIsValid(t *testing.T) {
	s := eventSchema(t)
	lines := bytes.Split(bytes.TrimSpace(contractFile(t, "examples/refund/events-expired.jsonl")), []byte("\n"))
	expired := 0
	for i, line := range lines {
		var event map[string]any
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("line %d: %v", i+1, err)
		}
		if got := s.Validate(event); len(got) != 0 {
			t.Errorf("line %d: got problems %v, want none", i+1, got)
		}
		if event["name"] == "approval.expired" {
			expired++
		}
	}
	if expired != 1 {
		t.Errorf("got %d approval.expired, want 1", expired)
	}
}

func TestAMapInAnEventTakesFreeFormContent(t *testing.T) {
	step := `{"id":"a","path":"a","kind":"approval"}`
	cases := []struct {
		name  string
		event string
	}{
		{"snapshot", `{"type":"STATE_SNAPSHOT","timestamp":1,"runId":"r","snapshot":{"any":{"thing":1}}}`},
		{"a custom value with no shape", `{"type":"CUSTOM","timestamp":1,"runId":"r","name":"approval.skipped",` +
			`"value":{"any":{"thing":1}}}`},
		{"shows", `{"type":"CUSTOM","timestamp":1,"runId":"r","name":"approval.requested","value":{"approvalId":"p",` +
			`"step":` + step + `,"approvers":["a"],"count":1,"shows":{"any":{"thing":1}}}}`},
		{"proposed", `{"type":"CUSTOM","timestamp":1,"runId":"r","name":"approval.requested","value":{"approvalId":"p",` +
			`"step":` + step + `,"approvers":["a"],"count":1,"proposed":{"any":{"thing":1}}}}`},
		{"change", `{"type":"CUSTOM","timestamp":1,"runId":"r","name":"approval.answered","value":{"approvalId":"p",` +
			`"decision":"approved","by":"a","change":{"any":{"thing":1}}}}`},
	}
	s := eventSchema(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := s.Validate(decoded(t, tc.event)); len(got) != 0 {
				t.Errorf("got problems %v, want none", got)
			}
		})
	}
}

func TestEventsThatBreakTheContractAreRefused(t *testing.T) {
	cases := []struct {
		name  string
		event string
	}{
		{"status outside the enum", `{"type":"STEP_FINISHED","timestamp":1,"runId":"r","seq":1,"stepName":"a",` +
			`"step":{"id":"a","path":"a","kind":"code"},"status":"broken"}`},
		{"seq zero", `{"type":"RUN_ERROR","timestamp":1,"runId":"r","seq":0,"message":"m"}`},
		{"unknown custom name", `{"type":"CUSTOM","timestamp":1,"runId":"r","name":"nope","value":{}}`},
		{"money through the cross-document ref", `{"type":"RUN_FINISHED","timestamp":1,"runId":"r","outcome":"completed",` +
			`"cost":{"money":{"amount":1,"currency":"euro"}}}`},
		{"custom value with an extra field", `{"type":"CUSTOM","timestamp":1,"runId":"r","name":"write.sent",` +
			`"value":{"step":{"id":"a","path":"a","kind":"tool"},"operationId":"op","extra":1}}`},
		{"unknown field on an event", `{"type":"RUN_ERROR","timestamp":1,"runId":"r","message":"m","extra":1}`},
		{"field of another event type", `{"type":"RUN_ERROR","timestamp":1,"runId":"r","message":"m","outcome":"failed"}`},
		{"unknown field on a custom event", `{"type":"CUSTOM","timestamp":1,"runId":"r","name":"wait.ended",` +
			`"value":{"step":{"id":"a","path":"a","kind":"tool"}},"extra":1}`},
	}
	s := eventSchema(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := s.Validate(decoded(t, tc.event)); len(got) == 0 {
				t.Errorf("got no problem, want one")
			}
		})
	}
}
