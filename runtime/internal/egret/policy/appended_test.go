package policy

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// canaryEmail is the made-up reach address no record or observed block may carry.
const canaryEmail = "canary@example.test"

// @obligation UE-21
// TestUE21APolicyTheRouteAppendedStartsThePause proves a removal the policy route appended itself, not through Offer,
// starts the team-of-two pause, and the first policy or one the store does not hold starts nothing.
func TestUE21APolicyTheRouteAppendedStartsThePause(t *testing.T) {
	p := seedPair(t)
	if err := p.keeper.Appended(p.first.Signed); err != nil {
		t.Fatalf("the first policy gave %v", err)
	}
	next := nextOf(t, p.first, without(p.ring.b, p.b2))
	payload := payloadOf(t, next)
	signed := chain.Signed{
		Digest: chain.DigestOf(payload), Payload: payload, Bundle: bundleOf(t, payload, p.ring.a, p.a2),
		Signers: []string{string(p.ring.a.entry.KeyID), string(p.a2.entry.KeyID)},
	}
	if err := p.keeper.Appended(signed); err != nil {
		t.Fatalf("a policy the store does not hold gave %v", err)
	}
	if paused, _ := p.keeper.Paused(context.Background()); len(paused) != 0 {
		t.Fatalf("a policy the store does not hold paused %+v", paused)
	}
	if err := p.keeper.Store.Append(signed); err != nil {
		t.Fatal(err)
	}
	if err := p.keeper.Appended(signed); err != nil {
		t.Fatal(err)
	}
	if paused, err := p.keeper.Paused(context.Background()); err != nil || len(paused) != 2 {
		t.Fatalf("the appended removal paused %+v %v, want both of B's keys", paused, err)
	}
}
