package inputcheck_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/inputcheck"
)

const orderSchema = `{"type":"object","required":["id"],"properties":{"id":{"type":"string"}}}`

func TestAC62AValueIsCheckedAgainstItsSchemaAndAMismatchIsOneSentence(t *testing.T) {
	if err := inputcheck.Against(nil, 1); err != nil {
		t.Fatalf("no schema gave %v", err)
	}
	if err := inputcheck.Against(json.RawMessage(orderSchema), map[string]any{"id": "o1"}); err != nil {
		t.Fatalf("a matching value gave %v", err)
	}
	err := inputcheck.Against(json.RawMessage(orderSchema), map[string]any{"id": 1})
	if !errors.Is(err, inputcheck.ErrInput) || !strings.HasPrefix(err.Error(), inputcheck.ErrInput.Error()+": ") {
		t.Fatalf("a mismatch gave %v", err)
	}
	if err := inputcheck.Against(json.RawMessage(`{"type":`), 1); !errors.Is(err, inputcheck.ErrInput) {
		t.Fatalf("a broken schema gave %v", err)
	}
	if err := inputcheck.Against(json.RawMessage(orderSchema), func() {}); !errors.Is(err, inputcheck.ErrInput) {
		t.Fatalf("a value that is no JSON gave %v", err)
	}
}

func TestAC62ACompiledSchemaIsKeptAndChecksAsBefore(t *testing.T) {
	var c inputcheck.Compiled
	for range 2 {
		if err := c.Check(json.RawMessage(orderSchema), map[string]any{"id": "o1"}); err != nil {
			t.Fatalf("a matching value gave %v", err)
		}
	}
	if err := c.Check(json.RawMessage(orderSchema), map[string]any{}); !errors.Is(err, inputcheck.ErrInput) {
		t.Fatalf("a missing field gave %v", err)
	}
	if err := c.Check(nil, 1); err != nil {
		t.Fatalf("no schema gave %v", err)
	}
	if err := c.Check(json.RawMessage(`{"type":`), 1); !errors.Is(err, inputcheck.ErrInput) {
		t.Fatalf("a broken schema gave %v", err)
	}
}

func TestAnOutputThatDoesNotMatchIsNamedWithItsProblem(t *testing.T) {
	err := inputcheck.Against(json.RawMessage(orderSchema), map[string]any{})
	got := inputcheck.OutputRefused("refund", err)
	if !strings.HasPrefix(got, "The output of refund does not match its output schema: ") ||
		strings.Contains(got, inputcheck.ErrInput.Error()) {
		t.Fatalf("got %q", got)
	}
}
