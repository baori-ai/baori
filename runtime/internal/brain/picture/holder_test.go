package picture_test

import (
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
)

// @obligation AC-93
// TestSinceMovesOnlyWithTheHolder files a state change under the same holder, then a holder change, and finds since
// moved only for the holder change.
func TestSinceMovesOnlyWithTheHolder(t *testing.T) {
	w := newWorld(t)
	held := func(kind, name, state string, at time.Time) brain.Happening {
		h := signup(stripe, "evt_"+at.Format(time.RFC3339), at, key(stripe, keyCustomer, "cus_1"))
		h.Touches[0].State, h.Touches[0].Holder = state, &brain.Holder{Kind: kind, Name: name}
		return h
	}
	id := filed(t, w, held(brain.HolderAgent, "onboarding", "new", noon())).Things[0]
	filed(t, w, held(brain.HolderAgent, "onboarding", "active", noon().Add(time.Hour)))
	thing, _, err := w.picture.Thing(context.Background(), tenant, id)
	must(t, err)
	if thing.State != "active" || !thing.Since.Equal(noon()) {
		t.Fatalf("a state change moved since: %+v", thing)
	}
	filed(t, w, held(brain.HolderPerson, finance, "active", noon().Add(2*time.Hour)))
	thing, _, err = w.picture.Thing(context.Background(), tenant, id)
	must(t, err)
	if !thing.Since.Equal(noon().Add(2*time.Hour)) || thing.Holder.Name != finance {
		t.Fatalf("a holder change did not move since: %+v", thing)
	}
	filed(t, w, held(brain.HolderPerson, finance, "new", noon().Add(time.Hour)))
	late, _, _ := w.picture.Thing(context.Background(), tenant, id)
	if late.State != "active" {
		t.Fatalf("a late happening overwrote a newer state: %+v", late)
	}
}
