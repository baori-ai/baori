package policy

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// pinEnvironment is the environment the pin tests release to.
const pinEnvironment = "staging"

// TestAnExpiredPolicyHoldsProduction proves production is refused with production-policy-expired from the instant the
// policy in force expires by the server's clock: one second before it passes, exactly at and one second after it is
// refused, and an expiry that does not read is expired.
func TestAnExpiredPolicyHoldsProduction(t *testing.T) {
	policy := basePolicy(newRing(t))
	expires := at(t, string(policy.ExpiresAt))
	cases := map[time.Duration]string{
		-time.Second: "", 0: chain.CodePolicyExpired, time.Second: chain.CodePolicyExpired,
	}
	for offset, code := range cases {
		now := expires.Add(offset)
		err := Expired(policy, now)
		if code == "" && err != nil {
			t.Fatalf("at %s got %v, want production let through", now, err)
		}
		if code != "" {
			refusedWith(t, err, code)
		}
	}
	policy.ExpiresAt = notATime
	refusedWith(t, Expired(policy, at(t, september)), chain.CodePolicyExpired)
}

// TestAlarmsCarryExpiry proves the store's alarms for observed state: nothing before the first policy, and the policy
// in force expired by the clock.
func TestAlarmsCarryExpiry(t *testing.T) {
	empty, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if alarm, err := empty.Alarm(at(t, september)); err != nil || alarm.Expired || alarm.Glass != nil {
		t.Fatalf("got %+v %v, want no alarm before the first policy", alarm, err)
	}
	s := seed(t)
	if alarm, err := s.keeper.Store.Alarm(at(t, string(s.first.Policy.ExpiresAt))); err != nil || !alarm.Expired {
		t.Fatalf("got %+v %v, want the expired policy raised", alarm, err)
	}
}

// TestAlarmCarriesTheLastBreakGlass proves observed state's alarm carries the last break glass with how many old
// devices it warned and the end of its hold, and a break glass record that does not read is reported.
func TestAlarmCarriesTheLastBreakGlass(t *testing.T) {
	s := seed(t)
	if _, err := s.keeper.Glass(s.glassBundle(t, nil, s.ring.n)); err != nil {
		t.Fatal(err)
	}
	alarm, err := s.keeper.Store.Alarm(s.now)
	if err != nil || alarm.Expired || alarm.Glass == nil || alarm.Glass.Warned != 3 ||
		!alarm.Glass.BlockedUntil.Equal(s.now.Add(HoldFor)) {
		t.Fatalf("got %+v %v, want the break glass warning for three old devices", alarm, err)
	}
	if err := os.WriteFile(filepath.Join(s.keeper.Store.dir, "1-x"+glassSuffix), []byte("{"), fileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := s.keeper.Store.Alarm(s.now); err == nil {
		t.Fatal("got a break glass record that does not read passed over")
	}
}

// TestAnEarlierPolicyKeepsOnlyWhatIsStillTrusted proves a release naming an earlier policy signs only with what the
// policy in force still lists unchanged: a key demoted or rewritten since, a removed key and a CI identity dropped
// since are gone, and a key and CI identity kept unchanged stay.
func TestAnEarlierPolicyKeepsOnlyWhatIsStillTrusted(t *testing.T) {
	ring := newRing(t)
	earlier := basePolicy(ring)
	earlier.Keys = entries(ring.a, ring.b, ring.test, ring.outside)
	addGitHub(&earlier)
	kept := earlier.CIIdentities[0]
	dropped := gitHub(map[string]string{claimRepository: "1", claimOwner: "2", claimWorkflow: "w", claimRef: mainRef})
	earlier.CIIdentities = append(earlier.CIIdentities, dropped)
	now := basePolicy(ring)
	now.Keys = entries(ring.a, ring.b, ring.test)
	now.Keys[1].Scope = []string{chain.ScopeTest}
	now.CIIdentities = []contract.TrustPolicyCIIdentitiesItem{kept}
	current := currentOf(t, now, string(ring.test.entry.KeyID))
	trusted := StillTrusted(earlier, current)
	var ids []string
	for _, key := range trusted.Keys {
		ids = append(ids, string(key.KeyID))
	}
	if !slices.Equal(ids, []string{string(ring.a.entry.KeyID)}) {
		t.Fatalf("got keys %v, want only the key kept unchanged and never removed", ids)
	}
	if len(trusted.CIIdentities) != 1 || !sameIdentity(trusted.CIIdentities[0], kept) {
		t.Fatalf("got CI identities %v, want only the one kept unchanged", trusted.CIIdentities)
	}
	if len(earlier.Keys) != 4 || len(earlier.CIIdentities) != 2 {
		t.Fatal("got the earlier policy changed in place")
	}
}

// TestAReleaseSequenceKeepsItsPolicy proves a release may name the current policy, or the earlier policy its own
// release sequence was first admitted under, and no other policy ever accepted.
func TestAReleaseSequenceKeepsItsPolicy(t *testing.T) {
	s := seed(t)
	store := s.keeper.Store
	first := s.first.Signed.Digest
	if err := store.Pin(pinEnvironment, 7, first); err != nil {
		t.Fatal(err)
	}
	if err := store.Pin(pinEnvironment, 7, first); err != nil {
		t.Fatalf("got %v, want pinning the same policy again to change nothing", err)
	}
	next := nextOf(t, s.first, withPeople())
	if _, _, err := s.keeper.Offer(bundleOf(t, payloadOf(t, next), s.ring.a)); err != nil {
		t.Fatal(err)
	}
	current, _, _ := store.Current()
	if err := store.Pin(pinEnvironment, 7, current.Digest); !errors.Is(err, ErrPinned) {
		t.Fatalf("got %v, want ErrPinned", err)
	}
	cases := []struct {
		environment string
		sequence    int64
		named       string
		want        bool
	}{
		{pinEnvironment, 8, current.Digest, true},
		{pinEnvironment, 7, first, true},
		{pinEnvironment, 8, first, false},
		{"production", 7, first, false},
	}
	for _, c := range cases {
		if got, err := store.Admits(c.environment, c.sequence, c.named); err != nil || got != c.want {
			t.Fatalf("%s %d: got %v %v, want %v", c.environment, c.sequence, got, err, c.want)
		}
	}
}

// TestPinsFailClosed proves a pin folder that cannot be made or read refuses rather than admitting a policy.
func TestPinsFailClosed(t *testing.T) {
	s := seed(t)
	store := s.keeper.Store
	if err := os.WriteFile(filepath.Join(store.dir, pinsFolder), nil, fileMode); err != nil {
		t.Fatal(err)
	}
	if err := store.Pin(pinEnvironment, 1, s.first.Signed.Digest); err == nil {
		t.Fatal("got a pin written although its folder cannot be made")
	}
	if _, _, err := store.PinnedTo(pinEnvironment, 1); err == nil {
		t.Fatal("got a pin read although its folder is a file")
	}
	for _, bad := range []string{"../escape", "Staging", ""} {
		if err := store.Pin(bad, 1, s.first.Signed.Digest); err == nil {
			t.Fatalf("got the environment %q pinned, want it refused", bad)
		}
	}
	if _, err := store.Admits(pinEnvironment, 0, chain.DigestOf([]byte("earlier"))); err == nil {
		t.Fatal("got release sequence 0 read, want it refused")
	}
	empty, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := empty.Admits(pinEnvironment, 1, s.first.Signed.Digest); err != nil || ok {
		t.Fatalf("got %v %v, want nothing admitted before the first policy", ok, err)
	}
}

// observedAt is the observed trust policy summary of a store at a time.
func observedAt(t *testing.T, store *Store, now time.Time) *egret.PolicySummary {
	t.Helper()
	return store.Observed(func() time.Time { return now })(t.Context())
}

// @obligation AC-36
// TestObservedSaysThePolicyExpired proves observed state's trust policy summary says when the policy in force has
// expired, and is left out before the first policy.
func TestObservedSaysThePolicyExpired(t *testing.T) {
	s := seed(t)
	summary := observedAt(t, s.keeper.Store, at(t, string(s.first.Policy.ExpiresAt)))
	if summary == nil || !summary.Expired || summary.BreakGlass != nil {
		t.Fatalf("got %+v, want the expired policy and no break glass", summary)
	}
	empty, _ := OpenStore(t.TempDir())
	if summary := observedAt(t, empty, s.now); summary != nil {
		t.Fatalf("got %+v, want none before the first policy", summary)
	}
}

// @obligation AC-3
// TestObservedCarriesTheLastBreakGlass proves observed state's trust policy summary carries the last break glass as
// times, a digest and a count, with no key, label or person, and alarms that do not read leave the summary without
// them.
func TestObservedCarriesTheLastBreakGlass(t *testing.T) {
	s := seed(t)
	if _, err := s.keeper.Glass(s.glassBundle(t, nil, s.ring.n)); err != nil {
		t.Fatal(err)
	}
	summary := observedAt(t, s.keeper.Store, s.now)
	raw, _ := json.Marshal(summary)
	want := egret.BreakGlassWarning{
		At: s.now.Unix(), Digest: summary.Digest, BlockedUntil: s.now.Add(HoldFor).Unix(), Warned: 3,
	}
	if summary.Expired || summary.BreakGlass == nil || *summary.BreakGlass != want ||
		strings.Contains(string(raw), "public_key") || strings.Contains(string(raw), "person") {
		t.Fatalf("got %s, want the break glass of the policy in force warning three old devices and nothing else", raw)
	}
	if err := os.WriteFile(filepath.Join(s.keeper.Store.dir, "1-x"+glassSuffix), []byte("{"), fileMode); err != nil {
		t.Fatal(err)
	}
	if summary := observedAt(t, s.keeper.Store, s.now); summary == nil || summary.BreakGlass != nil {
		t.Fatalf("got %+v, want the summary without alarms that do not read", summary)
	}
}
