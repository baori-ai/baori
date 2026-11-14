package answering_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/answering"
)

const (
	amount   = "amount"
	refundID = "re_1"
)

const refundOutput = `{"type":"object","required":["amount","id"],"properties":{"amount":{"type":"integer"},` +
	`"id":{"type":"string"}}}`

func TestAC29ASettlementMissingOrWrongFieldsIsRefusedNamingExactlyThem(t *testing.T) {
	output := json.RawMessage(refundOutput)
	if needs := answering.Needs(output); !slices.Equal(needs, []string{amount, "id"}) {
		t.Errorf("the needs must be the required fields, got %v", needs)
	}
	_, err := answering.Settled(output, map[string]any{"id": refundID})
	if !errors.Is(err, answering.ErrSettleOutput) || !strings.HasSuffix(err.Error(), "it needs amount") {
		t.Errorf("a missing field must be named, got %v", err)
	}
	_, err = answering.Settled(output, map[string]any{"id": refundID, amount: "secret-ish"})
	if !errors.Is(err, answering.ErrSettleOutput) || !strings.Contains(err.Error(), "amount") ||
		strings.Contains(err.Error(), "secret-ish") {
		t.Errorf("a wrong field must be named without its value, got %v", err)
	}
	if _, err := answering.Settled(json.RawMessage(`{"type":7,"required":["a"]}`), map[string]any{"a": 1}); err == nil {
		t.Error("a schema that cannot be read must refuse")
	}
}

func TestAC30AC31AValidSettlementIsKeptAndANeedlessOneGivesNothing(t *testing.T) {
	kept, err := answering.Settled(json.RawMessage(refundOutput), map[string]any{"id": refundID, amount: 5.0})
	if err != nil || kept[amount] != 5.0 {
		t.Errorf("a valid output must be kept, got %v %v", kept, err)
	}
	if kept, err := answering.Settled(json.RawMessage(`{"type":"object"}`), nil); kept != nil || err != nil {
		t.Errorf("a schema that needs nothing settles as today, got %v %v", kept, err)
	}
}
