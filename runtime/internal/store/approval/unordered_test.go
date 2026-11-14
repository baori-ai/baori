package approval_test

import (
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/approval"
)

const (
	currencyField  = "currency"
	recipientField = "recipient"
	expressField   = "express"
)

func TestTD01M6JMVC1NAChangeToAFieldWithNoOrderIsNamed(t *testing.T) {
	held := &store.Approval{
		Proposed: map[string]any{currencyField: "EUR", amountField: 140.0, "code": "A-1", expressField: false},
		Shows:    map[string]any{recipientField: nil},
		Agreed: map[string]any{
			currencyField: "USD", amountField: 80.0, "code": "A-0", expressField: true, recipientField: "bo",
		},
	}
	got := approval.Unordered(held)
	if want := []string{currencyField, expressField, recipientField}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := approval.Unordered(&store.Approval{}); len(got) != 0 {
		t.Errorf("got %v for no change", got)
	}
}
