package approval_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func amountApproval(proposed any, kind string) store.Approval {
	const amount = "amount"
	kinds := map[string]string{}
	if kind != "" {
		kinds[amount] = kind
	}
	return store.Approval{
		ID: "refund", Approvers: []string{approver}, Count: 1, Status: store.ApprovalPending,
		CanChange: []string{amount}, ChangeKinds: kinds, Proposed: map[string]any{amount: proposed},
	}
}

// @obligation AC-19
// TestAC19ARefusedValueIsWrittenAsTheJSONThePersonSent proves every refusal of a change holds the value as JSON, never
// in Go's own form, whichever rule refuses it.
func TestAC19ARefusedValueIsWrittenAsTheJSONThePersonSent(t *testing.T) {
	object := map[string]any{"value": float64(1), "note": "<b>"}
	for name, c := range map[string]struct {
		proposed any
		kind     string
		change   any
		want     string
	}{
		"over a number":       {float64(140), "", object, `not {"note":"<b>","value":1}`},
		"over digits in text": {"140.00", "", object, `{"note":"<b>","value":1} cannot be compared`},
		"over nothing to compare": {
			map[string]any{"a": true}, "", []any{"x", float64(2)}, `no number to compare ["x",2] to`,
		},
		"over a text mark": {"Follow-up", bind.KindText, object, `takes text, not {"note":"<b>","value":1}`},
		"a large number":   {float64(1000000), "", float64(2500000), "amount is 1000000 and"},
	} {
		t.Run(name, func(t *testing.T) {
			err := answerPath(t, amountApproval(c.proposed, c.kind), map[string]any{"amount": c.change})
			if !errors.Is(err, store.ErrRaised) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want a refusal holding %s", err, c.want)
			}
			if strings.Contains(err.Error(), "map[") {
				t.Errorf("the refusal holds Go's own form: %v", err)
			}
		})
	}
}
