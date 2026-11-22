package phasehwire_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/server"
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

// @obligation AC-82
// @obligation AC-83
// TestMomosLicenceReadsTheConnectorsSnapshotOnceWired wires guards over the settings serve gives them: the snapshot
// the Egret connector holds, verified against Egret's pinned document key, grants Momo; a snapshot signed by another
// key, one without module.momo and none at all leave the switch disabled with its reason; and only a guard started
// under baori dev lets Momo through with no snapshot.
func TestMomosLicenceReadsTheConnectorsSnapshotOnceWired(t *testing.T) {
	trusted, other := snapshotSigner(t), snapshotSigner(t)
	withEnv := func(env func(string) string) option {
		return func(_ *guard, in *phasehwire.Inputs) { in.Env = env }
	}
	cases := map[string]struct {
		options []option
		want    string
	}{
		"a verified snapshot that grants Momo": {[]option{withEnv(connectorHolding(t, trusted, trusted,
			learning.GrantMomo))}, "granted"},
		"a snapshot signed by another key": {[]option{withEnv(connectorHolding(t, other, trusted,
			learning.GrantMomo))}, "snapshot-unsigned"},
		"a verified snapshot without the grant": {[]option{withEnv(connectorHolding(t, trusted, trusted,
			"module.other"))}, "no-grant"},
		"no snapshot":                 {nil, "no-grant"},
		"no snapshot under baori dev": {[]option{func(_ *guard, in *phasehwire.Inputs) { in.Dev = true }}, "dev"},
	}
	for name, c := range cases {
		if got := wiredGuard(t, c.options...).setupReason(t); got != c.want {
			t.Errorf("%s: the switch shows %s, want %s", name, got, c.want)
		}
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
