package bind_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/bind"
)

const (
	amount  = "amount"
	order   = "orderId"
	changed = "amount changed"
)

func TestDigestIsCanonical(t *testing.T) {
	cases := []struct {
		name  string
		left  any
		right any
		same  bool
	}{
		{"key order", map[string]any{"a": 1, "b": 2}, map[string]any{"b": 2, "a": 1}, true},
		{"number type", map[string]any{"a": 120}, map[string]any{"a": 120.0}, true},
		{
			"nested key order",
			map[string]any{"a": map[string]any{"x": 1, "y": 2}},
			map[string]any{"a": map[string]any{"y": 2, "x": 1}},
			true,
		},
		{"changed value", map[string]any{"a": 120}, map[string]any{"a": 130}, false},
		{"extra field", map[string]any{"a": 1}, map[string]any{"a": 1, "b": 2}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			left, err := bind.Digest(tc.left)
			if err != nil {
				t.Fatalf("digest: %v", err)
			}
			right, err := bind.Digest(tc.right)
			if err != nil {
				t.Fatalf("digest: %v", err)
			}
			if got := left == right; got != tc.same {
				t.Errorf("got same=%v, want %v (%s, %s)", got, tc.same, left, right)
			}
			if !strings.HasPrefix(left, "sha256:") {
				t.Errorf("got %s, want the sha256 prefix", left)
			}
		})
	}
}

func TestDigestRefusesWhatIsNotJSON(t *testing.T) {
	if _, err := bind.Digest(make(chan int)); err == nil {
		t.Errorf("got no error, want one")
	}
}

func TestApplyLaysChangesOverWhatWasProposed(t *testing.T) {
	proposed := map[string]any{order: "1042", amount: 140}
	got := bind.Apply(proposed, map[string]any{amount: 120})
	if got[amount] != 120 || got[order] != "1042" {
		t.Errorf("got %v, want amount 120 on order 1042", got)
	}
	if proposed[amount] != 140 {
		t.Errorf("the proposal changed: %v", proposed)
	}
	if got := bind.Apply(nil, nil); got == nil {
		t.Errorf("got nil, want an empty input")
	}
}

func TestCheckAllowsOnlyTheApprovedInput(t *testing.T) {
	approved := map[string]any{order: "1042", amount: 120.0}
	cases := []struct {
		name  string
		input any
		want  string
	}{
		{"the approved values", map[string]any{order: "1042", amount: 120}, ""},
		{"a changed hidden field", map[string]any{order: "9", amount: 120.0}, "orderId changed"},
		{"another amount", map[string]any{order: "1042", amount: 130.0}, changed},
		{"the amount before the change", map[string]any{order: "1042", amount: 140.0}, changed},
		{"a field added", map[string]any{order: "1042", amount: 120.0, "x": 1}, "x changed"},
		{"a field removed", map[string]any{order: "1042"}, changed},
		{"not an object", "1042", "not an object"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := bind.Check(approved, tc.input)
			if tc.want == "" {
				if err != nil {
					t.Errorf("got %v, want no error", err)
				}
				return
			}
			if !errors.Is(err, bind.ErrChanged) || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want ErrChanged naming %q", err, tc.want)
			}
		})
	}
}

func TestCheckReportsAValueThatIsNotJSON(t *testing.T) {
	cases := []struct {
		name     string
		approved map[string]any
		input    map[string]any
	}{
		{"in the input", map[string]any{"a": 1}, map[string]any{"a": make(chan int)}},
		{"in the approval", map[string]any{"a": make(chan int)}, map[string]any{"a": 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := bind.Check(tc.approved, tc.input)
			if err == nil || errors.Is(err, bind.ErrChanged) {
				t.Errorf("got %v, want an encoding error", err)
			}
		})
	}
}

// @obligation AC-38
func TestCheckCarriedHoldsOnlyTheApprovedFields(t *testing.T) {
	approved := map[string]any{order: "1042", amount: 120.0}
	cases := []struct {
		name  string
		input any
		want  string
	}{
		{"the approved values", map[string]any{order: "1042", amount: 120}, ""},
		{"a field of its own", map[string]any{order: "1042", amount: 120.0, "queue": "manual"}, ""},
		{"another amount", map[string]any{order: "1042", amount: 99999.0}, changed},
		{"a field left out", map[string]any{order: "1042"}, changed},
		{"a string", "1042", "is not an object"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := bind.CheckCarried(approved, tc.input)
			if tc.want == "" {
				if err != nil {
					t.Errorf("got %v, want no error", err)
				}
				return
			}
			if !errors.Is(err, bind.ErrChanged) || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want ErrChanged naming %q", err, tc.want)
			}
		})
	}
}

// @obligation AC-46
func TestCheckComparesKeyPresenceAsWellAsValue(t *testing.T) {
	const note = "note"
	cases := []struct {
		name     string
		approved map[string]any
		input    map[string]any
		want     string
	}{
		{"a null added", map[string]any{amount: 1}, map[string]any{amount: 1, note: nil}, "note changed"},
		{"a null dropped", map[string]any{amount: 1, note: nil}, map[string]any{amount: 1}, "note changed"},
		{"a null kept", map[string]any{amount: 1, note: nil}, map[string]any{amount: 1, note: nil}, ""},
		{
			"a null added further down",
			map[string]any{amount: map[string]any{"x": 1}},
			map[string]any{amount: map[string]any{"x": 1, note: nil}},
			changed,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := bind.Check(tc.approved, tc.input)
			if tc.want == "" {
				if err != nil {
					t.Errorf("got %v, want no error", err)
				}
				return
			}
			if !errors.Is(err, bind.ErrChanged) || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want ErrChanged naming %q", err, tc.want)
			}
		})
	}
}

// @obligation AC-46
func TestCheckCarriedStillTakesAFieldOfItsOwnAndANullAsAbsent(t *testing.T) {
	const note = "note"
	cases := []struct {
		name     string
		approved map[string]any
		input    map[string]any
	}{
		{"a null of its own", map[string]any{amount: 1}, map[string]any{amount: 1, note: nil}},
		{"an approved null left out", map[string]any{amount: 1, note: nil}, map[string]any{amount: 1}},
		{"an approved null kept", map[string]any{amount: 1, note: nil}, map[string]any{amount: 1, note: nil}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := bind.CheckCarried(tc.approved, tc.input); err != nil {
				t.Errorf("got %v, want no error", err)
			}
		})
	}
}
