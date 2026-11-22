package hooks_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// @obligation AC-6
// TestAnEntryIDRoundTripsAndAForgedOneIsRefused reads every entry id back into its reference.
func TestAnEntryIDRoundTripsAndAForgedOneIsRefused(t *testing.T) {
	ref := hooks.EntryRef{
		Tenant: "acme", Family: hooks.FamilyMemory, Set: "customers",
		Entry: hooks.MemoryEntry("customers", "customer", "d1"),
	}
	back, err := hooks.ParseEntryRef(ref.ID())
	if err != nil || back != ref || ref.Entry != "customers|customer|d1" {
		t.Fatalf("the id %s read back as %+v (%v)", ref.ID(), back, err)
	}
	for _, forged := range []string{"!!", hooks.EntryRef{Family: "cache"}.ID(), "YQ"} {
		if _, err := hooks.ParseEntryRef(forged); !errors.Is(err, hooks.ErrBadRef) {
			t.Errorf("the forged id %q gave %v", forged, err)
		}
	}
}

// @obligation AC-6
// TestOnlyApprovedOrUnmarkedEntriesAreReadable holds the one predicate of every read path.
func TestOnlyApprovedOrUnmarkedEntriesAreReadable(t *testing.T) {
	if !hooks.Readable(nil) || !hooks.Readable(&memwire.Learning{State: hooks.StateApproved}) ||
		hooks.Readable(&memwire.Learning{State: hooks.StateWaiting}) {
		t.Error("the memory predicate is wrong")
	}
	if !hooks.ReadablePassage(kwire.Passage{}) ||
		!hooks.ReadablePassage(kwire.Passage{Learning: &kwire.Learning{State: hooks.StateApproved}}) ||
		hooks.ReadablePassage(kwire.Passage{Learning: &kwire.Learning{State: hooks.StateWaiting}}) {
		t.Error("the passage predicate is wrong")
	}
}
