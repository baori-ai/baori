package testenv

import (
	"bytes"
	"testing"
	"time"
)

const bo = "bo@example.com"

func heldStore(t *testing.T, dir string, fill byte) *Store {
	t.Helper()
	store, err := NewStore(dir, bytes.Repeat([]byte{fill}, 32), func() time.Time { return time.Unix(1_790_000_000, 0) })
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func put(t *testing.T, store *Store, held Held) {
	t.Helper()
	if _, err := store.Put(held); err != nil {
		t.Fatal(err)
	}
}

// TestAC26HeldMessagesAreFoundAndErasedByTheSubjectsID finds the held messages that name an id among their
// recipients or in their body, without case, leaves every other one and every one sealed under another key, and
// erases only what it found.
func TestAC26HeldMessagesAreFoundAndErasedByTheSubjectsID(t *testing.T) {
	dir := t.TempDir()
	store, other := heldStore(t, dir, 1), heldStore(t, dir, 2)
	put(t, store, Held{Recipients: []string{"Ana@Example.com "}, Message: []byte(`{"to":"x"}`)})
	put(t, store, Held{Recipients: []string{bo}, Message: []byte(`{"body":"for ANA@example.com"}`)})
	put(t, store, Held{Recipients: []string{bo}, Message: []byte(`{"body":"hello"}`)})
	put(t, other, Held{Recipients: []string{"ana@example.com"}, Message: []byte(`{}`)})
	cases := []struct {
		name string
		id   string
		want int
	}{
		{"recipient or body", "ana@example.com", 2},
		{"no id", "  ", 0},
		{"nobody held", "cy@example.com", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := len(store.HeldFor(c.id)); got != c.want {
				t.Fatalf("got %d, want %d", got, c.want)
			}
		})
	}
	removed, err := store.EraseFor("ana@example.com")
	if err != nil || removed != 2 {
		t.Fatalf("got %d (%v), want 2", removed, err)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Fatalf("got %d kept, want %d", got, want)
	}
	if got, want := len(other.HeldFor("ana@example.com")), 1; got != want {
		t.Fatalf("got %d under the other key, want %d", got, want)
	}
}

// TestAC26HeldEraseMatchesTheWholeIDNeverPartOfALongerOne erases "ann": the message for ann, as a recipient or a
// whole body value, goes, and the one for joanne@example.com, whose address only contains ann, stays.
func TestAC26HeldEraseMatchesTheWholeIDNeverPartOfALongerOne(t *testing.T) {
	store := heldStore(t, t.TempDir(), 1)
	put(t, store, Held{Recipients: []string{"joanne@example.com"}, Message: []byte(`{"to":"joanne@example.com"}`)})
	put(t, store, Held{Recipients: []string{bo}, Message: []byte(`{"body":"hi Joanne, from annabel"}`)})
	put(t, store, Held{Recipients: []string{"Ann"}, Message: []byte(`{"to":"x"}`)})
	put(t, store, Held{Recipients: []string{bo}, Message: []byte(`{"person":{"id":"ann"}}`)})
	removed, err := store.EraseFor("ann")
	if err != nil || removed != 2 {
		t.Fatalf("got %d removed (%v), want 2", removed, err)
	}
	kept := store.List()
	if len(kept) != 2 {
		t.Fatalf("got %d kept, want the 2 messages that only contain ann", len(kept))
	}
	if got := len(store.HeldFor("joanne@example.com")); got != 1 {
		t.Fatalf("got %d held for joanne@example.com, want 1", got)
	}
}
