package signin

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestAC48AC49DoctorStatesFlagASignInMadeUnderAnotherRedirectAddress(t *testing.T) {
	r := newRig(t)
	if states := r.s.States(tenant, nil); len(states) != 2 || states[1].State != StateNeeds || states[1].Address == "" {
		t.Fatalf("a connection not signed in needs sign-in with an address, got %+v", states)
	}
	r.signedIn(drive, ann)
	states := r.s.States(tenant, map[string]int{calendar: 4})
	if states[0] != (State{Connection: calendar, State: StatePeople, People: 4}) {
		t.Fatalf("AC-68 an end-user connection shows a count only, got %+v", states[0])
	}
	if states[1].State != StateSignedIn || states[1].Mismatch || states[1].Expires == nil {
		t.Fatalf("got %+v", states[1])
	}
	moved := r.service(table())
	moved.cfg.Public = "https://moved.example"
	if got := moved.States(tenant, nil)[1]; !got.Mismatch {
		t.Fatalf("AC-49 a sign-in under another redirect address is flagged, got %+v", got)
	}
	r.clock.add(Margin * 30)
	if got := r.s.States(tenant, nil)[1]; got.State != StateExpiring {
		t.Fatalf("a token inside the margin is expiring, got %+v", got)
	}
}

func TestAC43RemovingAConnectionFromTheTableWithdrawsItsSignInsAtStart(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, ann)
	r.signedIn(calendar, bob)
	tab := table()
	delete(tab.Connections, calendar)
	if gone := r.service(tab).Prune(context.Background(), tenant, "owner"); gone != 2 {
		t.Fatalf("want two sign-ins withdrawn, got %d", gone)
	}
	if _, err := r.row(calendar, ann); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("the row must be gone")
	}
	if r.s.Keep("keyed", tenant, ann, "x") == nil || r.s.Keep(drive, tenant, ann, "") == nil {
		t.Fatal("keep needs a person sign-in and a token")
	}
}
