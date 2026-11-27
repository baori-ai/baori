package phasehwire_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

// setupReason reads the reason the Momo switch shows on the setup route.
func (g *guard) setupReason(t *testing.T) string {
	t.Helper()
	setup := g.serve(http.MethodGet, "/api/learning/setup", "", phasehwire.Mounting{})
	var state struct {
		Disabled bool   `json:"disabled"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal(setup.Body.Bytes(), &state); setup.Code != http.StatusOK || err != nil {
		t.Fatalf("the setup answered %d: %s", setup.Code, setup.Body)
	}
	if state.Disabled != (state.Reason != "granted" && state.Reason != "dev") {
		t.Fatalf("the switch shows disabled %v with reason %s", state.Disabled, state.Reason)
	}
	return state.Reason
}

// entitledLicence gives the guard the settings of a licence folder holding Momo's licence, issued the day before
// noon for 30 days on an open account and signed by a key pair made for the test, whose public half the guard reads
// through the test-only keys setting.
func entitledLicence(t *testing.T) option {
	t.Helper()
	kit := licencetest.New(t, licence.Momo)
	return holdingLicence(t, kit, kit, licence.AccountOpen, nil)
}

// holdingLicence holds a licence signed by signer on an account in state, none when state is empty, with the test
// keys trusting the trusted kit, and the settings of extra besides.
func holdingLicence(t *testing.T, signer, trusted licencetest.Kit, state string, extra func(string) string) option {
	t.Helper()
	dir := t.TempDir()
	if state != "" {
		signer.Hold(t, dir, signer.Licence(noonOf().Add(-24*time.Hour), state))
	}
	own := trusted.Env(t, dir)
	return func(_ *guard, in *phasehwire.Inputs) {
		in.Env = func(name string) string {
			if value := own(name); value != "" || extra == nil {
				return value
			}
			return extra(name)
		}
	}
}

// @obligation AC-74 (PI-16)
// TestAc74MomoChecksItsLicenceDocumentOnceWired wires guards as serve does: Momo runs on a licence held for it,
// signed by its own Eliyce licence key; a verified permission snapshot granting module.momo with no licence leaves it
// off; a licence signed by another key, and one whose account is closed, leave it off with their reason while its
// switch stays kept; and only baori dev runs it with no licence.
func TestAc74MomoChecksItsLicenceDocumentOnceWired(t *testing.T) {
	egretKey := snapshotSigner(t)
	snapshot := connectorHolding(t, egretKey, egretKey, learning.GrantMomo)
	momo := licencetest.New(t, licence.Momo)
	cases := map[string]struct {
		options []option
		want    string
	}{
		"a licence held for Momo": {[]option{entitledLicence(t)}, "granted"},
		"a snapshot granting module.momo and no licence": {
			[]option{holdingLicence(t, momo, momo, "", snapshot)},
			licence.ReasonMissing,
		},
		"a licence signed by another key": {[]option{holdingLicence(t, licencetest.New(t, licence.Momo), momo,
			licence.AccountOpen, nil)}, licence.ReasonUnsigned},
		"no keys filled in": {
			[]option{func(_ *guard, in *phasehwire.Inputs) { in.Env = snapshot }},
			licence.ReasonKeyUnset,
		},
		"no licence under baori dev": {[]option{func(_ *guard, in *phasehwire.Inputs) { in.Dev = true }}, "dev"},
	}
	for name, c := range cases {
		if got := wiredGuard(t, c.options...).setupReason(t); got != c.want {
			t.Errorf("%s: the switch shows %s, want %s", name, got, c.want)
		}
	}
}

// @obligation AC-71
// TestAc71AClosedAccountStopsMomoAndKeepsItsDataOnceWired holds a licence whose Egret account is closed: Momo's
// switch shows it stopped with account_closed, and the switch a person turned on stays kept.
func TestAc71AClosedAccountStopsMomoAndKeepsItsDataOnceWired(t *testing.T) {
	kit := licencetest.New(t, licence.Momo)
	g := wiredGuard(t, holdingLicence(t, kit, kit, licence.AccountClosed, nil))
	switches := learntable.Switches{D: g.cases().D}
	on := learning.Switch{Agent: refund, On: true, By: approver, At: g.now}
	if err := switches.Set(context.Background(), tenant, on); err != nil {
		t.Fatal(err)
	}
	if got := g.setupReason(t); got != licence.ReasonClosed {
		t.Fatalf("the switch shows %s, want %s", got, licence.ReasonClosed)
	}
	kept, err := switches.Get(context.Background(), tenant, refund)
	if err != nil || !kept.On {
		t.Fatalf("the switch kept %+v (%v), want it still on", kept, err)
	}
}

// @obligation AC-73
// TestAReplayRunsOnTheGuardsEngineOnceWired replays a knowledge lesson's exposing case through lessons.replay on a
// guard whose engine and plans are mounted as serve mounts them: the case runs again on an engine of the replay's own,
// and its changed output passes the proof.
func TestAReplayRunsOnTheGuardsEngineOnceWired(t *testing.T) {
	g := wiredGuard(t)
	mounting := g.running(t, map[string]any{}, map[string]string{refund: refundPlan})
	g.w.Mount(server.New(server.Options{}), mounting)
	g.startMomo(t)
	id := g.propose(t, "knowledge", "data", orderID, policies)
	exposing := learning.Case{
		Agent: refund, Run: runOne, Sort: learning.SortExposing, Input: json.RawMessage(`{}`),
		Answers: json.RawMessage(`[]`), Output: json.RawMessage(`{"policy":"none"}`),
	}
	if err := g.cases().Keep(context.Background(), tenant, exposing); err != nil {
		t.Fatal(err)
	}
	replayed := g.call(agentMomo, "lessons.replay", accessRead, map[string]any{keyLesson: id})
	var card struct {
		Passed   bool `json:"passed"`
		Exposing int  `json:"exposing"`
	}
	if err := json.Unmarshal(jsonOf(t, replayed.output), &card); replayed.err != nil || err != nil || !card.Passed ||
		card.Exposing != 1 {
		t.Fatalf("lessons.replay gave %s (%v)", jsonOf(t, replayed.output), replayed.err)
	}
}
