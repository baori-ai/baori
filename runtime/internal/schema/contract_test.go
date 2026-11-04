package schema_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/schema"
)

func contractFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../../packages/contract"), name)
	if err != nil {
		t.Fatalf("reading the contract file %s: %v", name, err)
	}
	return data
}

func eventSchema(t *testing.T) *schema.Schema {
	t.Helper()
	s, err := schema.Compile("", contractFile(t, "schema/events.json"), contractFile(t, "schema/plan.json"))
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
