package policy

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

type seeded struct {
	keeper *Keeper
	audit  *bytes.Buffer
	now    time.Time
	ring   keyRing
	first  Current
}

func (s *seeded) clock() time.Time { return s.now }

func firstPolicy(ring keyRing) contract.TrustPolicy {
	policy := basePolicy(ring)
	policy.Sequence, policy.Previous = 1, nil
	return policy
}

func seed(t *testing.T) *seeded {
	t.Helper()
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &seeded{audit: &bytes.Buffer{}, now: at(t, september), ring: newRing(t)}
	s.keeper = &Keeper{Chain: newChain(t), Store: store, Audit: &chain.AuditLog{W: s.audit}, Clock: s.clock}
	s.first = currentOf(t, firstPolicy(s.ring))
	signed, err := s.keeper.Chain.First(bundleOf(t, s.first.Signed.Payload, s.ring.a))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Append(signed); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *seeded) glassBundle(t *testing.T, change func(*contract.TrustPolicy), signers ...testKey) []byte {
	t.Helper()
	next := nextOf(t, s.first, func(p *contract.TrustPolicy) {
		p.Keys = append(p.Keys, s.ring.n.entry)
		if change != nil {
			change(p)
		}
	})
	return bundleOf(t, payloadOf(t, next), signers...)
}

// TestBreakGlass appends a policy continuing the chain signed by one new presence key, writes its record and audit
// record, warns every device of the old policy and refuses production until 72 hours later by the clock, while the
// chain itself, and so staging, carries on.
//
// @obligation AC-3
func TestBreakGlass(t *testing.T) {
	s := seed(t)
	glass, err := s.keeper.Glass(s.glassBundle(t, nil, s.ring.n))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"laptop-a", "hardware-b", "test-key-a"}; !slices.Equal(glass.Warned, want) {
		t.Fatalf("warned %v, want %v", glass.Warned, want)
	}
	if current, ok, err := s.keeper.Store.Current(); err != nil || !ok || current.Digest != glass.Signed.Digest {
		t.Fatalf("got the current policy %v %v, want the break glass one", ok, err)
	}
	if !strings.Contains(s.audit.String(), `"event":"break-glass"`) {
		t.Fatalf("got the audit log %s, want a break-glass record", s.audit.String())
	}
	holdsProduction(t, s)
	s.now = at(t, september).Add(time.Hour)
	current, _, err := s.keeper.Chain.CurrentOf(mustHistory(t, s.keeper.Store))
	if err != nil {
		t.Fatal(err)
	}
	next := nextOf(t, current, withPeople())
	if _, stored, err := s.keeper.Offer(bundleOf(t, payloadOf(t, next), s.ring.n)); err != nil || !stored {
		t.Fatalf("got %v %v, want the chain to carry on during the hold", stored, err)
	}
}

func holdsProduction(t *testing.T, s *seeded) {
	t.Helper()
	ran := s.now
	for offset, refused := range map[time.Duration]bool{
		HoldFor - time.Second: true, HoldFor: false, HoldFor + time.Second: false,
	} {
		s.now = ran.Add(offset)
		err := s.keeper.Hold()
		if refused {
			refusedWith(t, err, codeBreakGlassHold)
		}
		if !refused && err != nil {
			t.Fatalf("at %v after break glass got %v, want production let through", offset, err)
		}
	}
}

func mustHistory(t *testing.T, store *Store) []chain.Signed {
	t.Helper()
	history, err := store.History()
	if err != nil {
		t.Fatal(err)
	}
	return history
}

// TestBreakGlassRefusals refuses a break glass that skips the sequence, is signed by a key the old policy holds or by
// a new key without presence, and leaves the store unchanged.
func TestBreakGlassRefusals(t *testing.T) {
	s := seed(t)
	silent := newKey(t, "silent", personN, false, chain.ScopeTest)
	cases := []struct {
		name   string
		bundle []byte
		code   string
	}{
		{name: skippedSequence, code: codeBreakGlassChain, bundle: s.glassBundle(t, func(p *contract.TrustPolicy) {
			p.Sequence++
		}, s.ring.n)},
		{name: "a wrong previous", code: codeBreakGlassChain, bundle: s.glassBundle(t, func(p *contract.TrustPolicy) {
			p.Previous = nil
		}, s.ring.n)},
		{name: "an old key", code: codeSignerOutside, bundle: s.glassBundle(t, nil, s.ring.a)},
		{name: "a new key without presence", code: codeSignerOutside, bundle: s.glassBundle(t, func(p *contract.TrustPolicy) {
			p.Keys = append(p.Keys, silent.entry)
		}, silent)},
	}
	for _, one := range cases {
		t.Run(one.name, func(t *testing.T) {
			_, err := s.keeper.Glass(one.bundle)
			refusedWith(t, err, one.code)
			if history := mustHistory(t, s.keeper.Store); len(history) != 1 {
				t.Fatalf("got %d policies, want the store unchanged", len(history))
			}
		})
	}
}

// TestBreakGlassByARemovedKeyIsRefused refuses a removed key even as the new key of a break glass policy.
func TestBreakGlassByARemovedKeyIsRefused(t *testing.T) {
	c := newChain(t)
	ring := newRing(t)
	current := currentOf(t, basePolicy(ring), string(ring.n.entry.KeyID))
	next := nextOf(t, current, func(p *contract.TrustPolicy) { p.Keys = append(p.Keys, ring.n.entry) })
	_, err := c.BreakGlass(current, bundleOf(t, payloadOf(t, next), ring.n), at(t, september))
	refusedWith(t, err, codeKeyRemoved)
	if _, err := c.BreakGlass(current, []byte(`{}`), at(t, september)); err == nil {
		t.Fatal("got a bundle that does not read accepted")
	}
}
