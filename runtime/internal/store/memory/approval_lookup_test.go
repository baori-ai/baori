package memory_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func TestAnApprovalIsReadWhateverItsStatus(t *testing.T) {
	m := memory.New()
	if _, err := m.Approval("none"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("got %v, want not found", err)
	}
	if err := m.CreateApproval(store.Approval{ID: "a", RunID: "r", Status: store.ApprovalDeclined}); err != nil {
		t.Fatal(err)
	}
	got, err := m.Approval("a")
	if err != nil || got.RunID != "r" || got.Status != store.ApprovalDeclined {
		t.Errorf("got %+v, %v", got, err)
	}
}
