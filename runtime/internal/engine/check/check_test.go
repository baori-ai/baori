package check_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/check"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	totalKey  = "total"
	skippedID = "small"
	askedID   = "large"
)

func of(op string, value any) *plan.Check {
	return &plan.Check{Read: totalKey, Op: op, Value: value}
}

func TestEvaluateJudgesEachOp(t *testing.T) {
	cases := []struct {
		name  string
		check *plan.Check
		read  any
		want  check.Answer
	}{
		{"over", of(">", 10), 11.0, check.True},
		{"not over", of(">", 10), 10.0, check.False},
		{"at least", of(">=", 10), 10.0, check.True},
		{"under", of("<", 10), 9.0, check.True},
		{"at most", of("<=", 10), 11.0, check.False},
		{"same number", of("===", 10), json.Number("10"), check.True},
		{"not same", of("!==", "a"), "a", check.False},
		{"same null", of("===", nil), nil, check.True},
		{"an object is never the same", of("===", 1), map[string]any{}, check.False},
		{"ordered on text", of(">", "a"), 1.0, check.CannotTell},
		{"unknown op", of("~", 1), 1.0, check.CannotTell},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := check.Evaluate(c.check, map[string]any{totalKey: c.read}); got != c.want {
				t.Errorf("got %d, want %d", got, c.want)
			}
		})
	}
}

func TestEvaluateCannotTellOnAnAbsentRead(t *testing.T) {
	if got := check.Evaluate(of(">", 1), map[string]any{}); got != check.CannotTell {
		t.Errorf("got %d", got)
	}
}

func TestNumberOfReadsEveryNumberShape(t *testing.T) {
	for _, value := range []any{json.Number("2"), 2, uint(2), 2.0} {
		if number, ok := check.NumberOf(value); !ok || number != 2 {
			t.Errorf("%T read as %v, %v", value, number, ok)
		}
	}
	if _, ok := check.NumberOf(json.Number("x")); ok {
		t.Error("a bad json number was read")
	}
	if _, ok := check.NumberOf("2"); ok {
		t.Error("text was read as a number")
	}
}

func TestStrictlyEqualNeverEqualsTextAndNumber(t *testing.T) {
	if check.StrictlyEqual("1", 1) {
		t.Error("text equalled a number")
	}
	if !check.StrictlyEqual(true, true) {
		t.Error("true did not equal true")
	}
}

func TestWordsSayTheCheck(t *testing.T) {
	if got := check.Words(of(">", 100.5)); got != "total > 100.5" {
		t.Errorf("got %q", got)
	}
	if got := check.ValueWords("a"); got != `"a"` {
		t.Errorf("got %q", got)
	}
	if got := check.ValueWords(make(chan int)); got == "" {
		t.Error("a value JSON cannot hold gave no words")
	}
}

func TestCrossesLineFindsTheFirstNumberPastIt(t *testing.T) {
	input := map[string]any{"a": []any{1.0, 200.0}, "b": 300.0, "text": "1042"}
	field, value, crossed := check.CrossesLine(of(">", 100), input)
	if !crossed || field != "a.1" || value != 200 {
		t.Fatalf("got %s, %v, %v", field, value, crossed)
	}
}

func TestCrossesLineAtTheLineDependsOnTheOp(t *testing.T) {
	if _, _, crossed := check.CrossesLine(of(">", 100), 100.0); crossed {
		t.Error("> crossed at the line")
	}
	if _, _, crossed := check.CrossesLine(of(">=", 100), 100.0); !crossed {
		t.Error(">= did not cross at the line")
	}
}

func TestCrossesLineHoldsOnlyUpperNumberChecks(t *testing.T) {
	if _, _, crossed := check.CrossesLine(of("<", 100), 500.0); crossed {
		t.Error("a lower check crossed")
	}
	if _, _, crossed := check.CrossesLine(of(">", "a"), 500.0); crossed {
		t.Error("a text line crossed")
	}
	if _, _, crossed := check.CrossesLine(of(">", 100), map[string]any{"a": []any{"b"}}); crossed {
		t.Error("no number crossed")
	}
}

func TestValueSeenReasonSaysWhyASkipCannotStand(t *testing.T) {
	seen := map[string]any{"order": map[string]any{"list": []any{"a"}, "total": 40.0}}
	cases := []struct {
		name  string
		input map[string]any
		want  string
	}{
		{"every leaf seen", map[string]any{"id": "a", "amount": 40}, ""},
		{"below zero", map[string]any{"amount": -1.0}, "the write's amount is -1, which is below zero"},
		{"not seen", map[string]any{"x": []any{"b"}}, `the write's x.0 is "b", which the false never saw`},
		{"text is not below zero", map[string]any{"id": "z"}, `the write's id is "z", which the false never saw`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := check.ValueSeenReason(c.input, seen); got != c.want {
				t.Errorf("got %q", got)
			}
		})
	}
}

func TestFieldWordsNameTheWholeInput(t *testing.T) {
	if check.FieldWords("") != "whole input" || check.FieldWords("a") != "a" {
		t.Error("field words are wrong")
	}
}

func TestSkippedCheckNeedsACondition(t *testing.T) {
	if check.SkippedCheck(&plan.Step{}) != nil {
		t.Error("a step with no condition gave a check")
	}
	want := of(">", 1)
	if check.SkippedCheck(&plan.Step{Condition: &plan.Condition{Check: want}}) != want {
		t.Error("the step's check did not come back")
	}
}

func TestSkipCrossedNamesTheApprovalTheFieldAndTheLine(t *testing.T) {
	err := check.SkipCrossed("ask", of(">", 100), map[string]any{"b": 300.0})
	if err == nil || !strings.Contains(err.Error(), "the approval at ask was skipped, and the fallback's b is 300") {
		t.Fatalf("got %v", err)
	}
	if err := check.SkipCrossed("ask", of(">", 100), map[string]any{"b": 3.0}); err != nil {
		t.Fatalf("an input under the line got %v", err)
	}
}

func TestSkipsCrossedHoldsAnInputToEachSkippedApprovalOnly(t *testing.T) {
	top := &plan.Plan{Steps: []plan.Step{
		{ID: skippedID, Kind: plan.KindApproval, Condition: &plan.Condition{Check: of(">", 100)}},
		{ID: askedID, Kind: plan.KindApproval, Condition: &plan.Condition{Check: of(">", 100)}},
	}}
	saved := map[string]store.StepResult{skippedID: {Binding: &store.Binding{Skipped: true}}, askedID: {}}
	result := func(path string) (store.StepResult, bool) { res, ran := saved[path]; return res, ran }
	over := map[string]any{"b": 300.0}
	if err := check.SkipsCrossed(top, []string{askedID, skippedID}, result, over); err == nil {
		t.Error("an input over the line of a skipped approval passed")
	}
	if err := check.SkipsCrossed(top, []string{askedID}, result, over); err != nil {
		t.Errorf("an approval that was not skipped gave %v", err)
	}
	if err := check.SkipsCrossed(top, []string{skippedID}, result, map[string]any{"b": 3.0}); err != nil {
		t.Errorf("an input under the line gave %v", err)
	}
}
