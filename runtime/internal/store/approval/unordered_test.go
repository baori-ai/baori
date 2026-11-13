package approval_test

import (
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/approval"
)

func TestTD01M6JMVC1NAChangeToAFieldWithNoOrderIsNamed(t *testing.T) {
	held := &store.Approval{
		Proposed: map[string]any{"currency": "EUR", "amount": 140.0, "code": "A-1", "express": false},
		Shows:    map[string]any{"recipient": nil},
		Agreed: map[string]any{
			"currency": "USD", "amount": 80.0, "code": "A-0", "express": true, "recipient": "bo",
		},
	}
	got := approval.Unordered(held)
	if want := []string{"currency", "express", "recipient"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := approval.Unordered(&store.Approval{}); len(got) != 0 {
		t.Errorf("got %v for no change", got)
	}
}
