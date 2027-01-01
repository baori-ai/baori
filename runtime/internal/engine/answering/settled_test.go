package answering_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/answering"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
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

func TestAC30AC31ASettledWriteHasItsOutcome(t *testing.T) {
	if answering.Outcome(true) != store.OpDone || answering.Outcome(false) != store.OpFailed {
		t.Error("a write that happened is done and one that did not is failed")
	}
}

func TestAC30AC31ASettledWriteKeepsItsOutputOrWhoSettledIt(t *testing.T) {
	refund := json.RawMessage(refundOutput)
	if kept, err := answering.Saved(refund, false, "sara", nil); kept != nil || err != nil {
		t.Errorf("a write that did not happen keeps nothing, got %v %v", kept, err)
	}
	if _, err := answering.Saved(refund, true, "sara", nil); !errors.Is(err, answering.ErrSettleOutput) {
		t.Errorf("a missing output must be refused, got %v", err)
	}
	supplied := map[string]any{"id": refundID, amount: 5.0}
	if kept, err := answering.Saved(refund, true, "sara", supplied); err != nil ||
		kept.(map[string]any)[amount] != 5.0 {
		t.Errorf("a valid output must be kept, got %v %v", kept, err)
	}
	kept, err := answering.Saved(json.RawMessage(`{"type":"object"}`), true, "sara", nil)
	if saved, _ := kept.(map[string]any); err != nil || saved["settledBy"] != "sara" || saved["happened"] != true {
		t.Errorf("with nothing required the saved value names who settled it, got %v %v", kept, err)
	}
}

func TestASettledStepIsDoneWithItsOutputOrFailedWithNoFallback(t *testing.T) {
	parked := store.StepResult{Status: events.StatusParked, Error: "no answer came back", Attempt: 2}
	if got := answering.Ended(parked, true, "dana", "kept"); got.Status != events.StatusDone || got.Error != "" ||
		got.Output != "kept" || got.Attempt != 2 || got.NoFallback {
		t.Errorf("a write that happened left %+v", got)
	}
	if got := answering.Ended(parked, false, "dana", nil); got.Status != events.StatusFailed || !got.NoFallback ||
		got.Error != "the write did not happen, dana said so" {
		t.Errorf("a write that did not happen left %+v", got)
	}
}
