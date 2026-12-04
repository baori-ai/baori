package door

import (
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

// @obligation AC-3
// TestAC3LoggedTypeIsTheDeclaredNameOrNotSubscribed proves a skipped event's type is logged as the name its route
// declares, and an undeclared, header-like value, or any type on a route with no events, as not subscribed.
func TestAC3LoggedTypeIsTheDeclaredNameOrNotSubscribed(t *testing.T) {
	const declared = "contact.creation"
	route := entries.Route{Events: &entries.Events{On: map[string]json.RawMessage{declared: nil}}}
	if got := (Skipped{Type: declared, ID: "7"}).LoggedType(route); got != declared {
		t.Errorf("a declared type logged as %q", got)
	}
	for _, other := range []string{"", "Bearer key-value-4c4c", "sha256=5f1c9a", declared + " "} {
		if got := (Skipped{Type: other}).LoggedType(route); got != NotSubscribed {
			t.Errorf("%q logged as %q, want %q", other, got, NotSubscribed)
		}
	}
	if got := (Skipped{Type: declared}).LoggedType(entries.Route{}); got != NotSubscribed {
		t.Errorf("a route with no events logged %q", got)
	}
}
