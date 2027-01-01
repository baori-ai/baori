package approved_test

import (
	"reflect"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/approved"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestAnApprovalAskedInSpiteOfAFalseSaysWhyBesideItsShowsAndInItsMessage(t *testing.T) {
	step := &plan.Step{Title: "Large refund"}
	plain := store.Approval{Path: "large", Shows: map[string]any{"amount": 140}}
	if got := approved.RequestText(step, plain, nil); got != "Large refund" {
		t.Errorf("a plain request says %q", got)
	}
	if got := approved.ShowsWithReasons(plain, nil); !reflect.DeepEqual(got, plain.Shows) {
		t.Errorf("a plain request shows %v", got)
	}
	doubted := plain
	doubted.FalseNotTrusted = "the guard is live"
	failed := []store.FailedStep{{Path: "screen", Error: "it broke"}, {Path: "score", Error: "late"}}
	if got, want := approved.RequestText(step, doubted, failed),
		"Large refund (the guard is live) (a step in this run failed: screen, score)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	want := map[string]any{
		"amount": 140, "baori.falseNotTrusted": "the guard is live", "baori.failedSteps": []any{
			map[string]any{"path": "screen", "error": "it broke"}, map[string]any{"path": "score", "error": "late"},
		},
	}
	if got := approved.ShowsWithReasons(doubted, failed); !reflect.DeepEqual(got, want) || len(doubted.Shows) != 1 {
		t.Errorf("got %v, want %v, with the approval's own shows as they were", got, want)
	}
}
