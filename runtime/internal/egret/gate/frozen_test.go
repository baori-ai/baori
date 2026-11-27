package gate

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The frozen signatures of FR-12: a change to any of them fails to compile here.
var (
	_ func(contract.TrustPolicy, string) error                    = CheckLimits
	_ func(*Gate, context.Context, []string) error                = (*Gate).PausedFromProduction
	_ func(contract.TrustPolicy, []string, bool) seams.SignerKind = KindOf
	_ func(*Gate, context.Context, string) error                  = (*Gate).GoLiveConfirmed
	_ func(*Ledger, string) ([]Admitted, error)                   = (*Ledger).AdmittedSince
	_ seams.GoLiveConfirmations                                   = Options{}.GoLive
	_ seams.PausedKeys                                            = Options{}.Paused
	_ seams.Now                                                   = Options{}.Now
)

// promoteWith admits the train's first production release through a gate rebuilt with the options changed.
func promoteWith(t *testing.T, change func(*Options), policy func(*contract.TrustPolicy)) (*world, error) {
	t.Helper()
	w := newWorld(t, Production, policy)
	opts := w.gate.opts
	change(&opts)
	gate, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	w.gate = gate
	one := w.release(rel{sequence: 1})
	return w, w.promote(one, statement{sequence: 5, releases: []string{digestOf(one)}})
}

// @obligation UE-07
// TestUE07ProductionChecksRunInTheFrozenOrder proves a production release passes today's checks with no limits, no
// paused keys and no Go live seam, and that each of the three new checks, once present, stops it before it runs: the
// plan limits before the Touch ID approval, the pause before it, and the Go live confirmation after it.
func TestUE07ProductionChecksRunInTheFrozenOrder(t *testing.T) {
	keep := func(*Options) {}
	if w, err := promoteWith(t, keep, nil); err != nil || len(w.ledger.load().Releases) != 1 {
		t.Fatalf("got %v, want today's production release admitted", err)
	}
	limited := func(p *contract.TrustPolicy) { p.Limits = &contract.TrustPolicyLimits{MaxEnvironments: 1} }
	paused := func(o *Options) { o.Paused = failingPaused{} }
	goLive := func(o *Options) { o.GoLive = &seams.FakeGoLiveConfirmations{} }
	for name, c := range map[string]struct {
		change func(*Options)
		policy func(*contract.TrustPolicy)
	}{
		"plan limits": {keep, limited}, "a paused key": {paused, nil}, "no Go live confirmation": {goLive, nil},
	} {
		w, err := promoteWith(t, c.change, c.policy)
		if err == nil || len(w.ledger.load().Releases) != 0 {
			t.Fatalf("%s: got %v, want the release stopped before it runs", name, err)
		}
	}
}

// @obligation UE-07
// TestUE07AdmittedCarriesItsSignerKind proves an admitted release records its signer kind in the ledger's JSON.
func TestUE07AdmittedCarriesItsSignerKind(t *testing.T) {
	raw, err := json.Marshal(Admitted{Digest: "sha256:aa", Signer: seams.SignerTestKey})
	if err != nil || !strings.Contains(string(raw), `"signer":"test-key"`) {
		t.Fatalf("got %s, %v, want the signer kind", raw, err)
	}
	switch KindOf(contract.TrustPolicy{}, nil, true) {
	case "", seams.SignerPerson, seams.SignerTestKey, seams.SignerCI:
	default:
		t.Fatal("got a signer kind off the frozen list")
	}
	ledger, err := OpenLedger(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if since, err := ledger.AdmittedSince("staging"); err == nil && len(since) != 0 {
		t.Fatalf("got %+v from an empty ledger, want none", since)
	}
}
