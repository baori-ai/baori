package phasehwire_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/brain/board"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/learning/inbox"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

// serve sends one request to the phase H routes the guard mounts, as Lina, whom the step-up gate in front of a
// guarded route signed in.
func (g *guard) serve(method, path, body string, m phasehwire.Mounting) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	for pattern, h := range g.w.Routes(m) {
		mux.Handle(pattern, h)
	}
	ctx := stepup.WithSigned(context.Background(), stepup.Signed{
		Person: approver, AuthTime: g.now, AMR: []string{stepup.MethodPasskey},
	})
	answered := httptest.NewRecorder()
	mux.ServeHTTP(answered, httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body)))
	return answered
}

// TestTheLearnedRoutesServeOnceWired reads the counts and the setup, switches Momo on as the signed-in person and
// finds no weekly report kept yet, on a guard whose connector holds a verified snapshot that grants Momo.
func TestTheLearnedRoutesServeOnceWired(t *testing.T) {
	g := wiredGuard(t, entitledSnapshot(t))
	g.w.Serving(func() []string { return []string{refund, "intake"} })
	none := phasehwire.Mounting{}
	if counts := g.serve(http.MethodGet, "/api/learning/counts", "", none); counts.Code != http.StatusOK ||
		!strings.Contains(counts.Body.String(), "intake") {
		t.Fatalf("the counts answered %d: %s", counts.Code, counts.Body)
	}
	if setup := g.serve(http.MethodGet, "/api/learning/setup", "", none); setup.Code != http.StatusOK {
		t.Fatalf("the setup answered %d: %s", setup.Code, setup.Body)
	}
	switched := g.serve(http.MethodPost, "/api/learning/switch", `{"agent":"refund","on":true}`, none)
	sw, err := (learntable.Switches{D: g.cases().D}).Get(context.Background(), tenant, refund)
	if switched.Code != http.StatusOK || err != nil || !sw.On || sw.By != approver {
		t.Fatalf("the switch answered %d: %s (%+v)", switched.Code, switched.Body, sw)
	}
	if report := g.serve(http.MethodGet, "/api/learning/report", "", none); report.Code != http.StatusNotFound {
		t.Fatalf("the report route answered %d before any report", report.Code)
	}
}

// @obligation AC-51
// TestATeachingStartsMomoOnceWired teaches a correction on a guard whose engine and plans folder are mounted as serve
// mounts them: the correction is kept and Momo's plan starts a run at once, entry teach, started by the signed-in
// person. A guard whose engine is not mounted yet, and one that does not serve Momo, refuse the correction.
func TestATeachingStartsMomoOnceWired(t *testing.T) {
	g := wiredGuard(t)
	correction := `{"agent":"refund","run":"run_1","correction":{"amount":40}}`
	taught := g.serve(http.MethodPost, "/api/learning/teach", correction, g.running(t, nil, map[string]string{
		agentMomo: momoPlan,
	}))
	var answer map[string]string
	if err := json.Unmarshal(taught.Body.Bytes(), &answer); taught.Code != http.StatusAccepted || err != nil {
		t.Fatalf("teaching answered %d: %s", taught.Code, taught.Body)
	}
	run, _, err := g.store.LoadRun(answer["run"])
	if err != nil || run.Agent != phasehwire.MomoAgent || run.Entry != phasehwire.TeachEntry ||
		run.Actor.Name != approver {
		t.Fatalf("the teach run is %+v (%v)", run, err)
	}
	kept, err := (learntable.Teach{D: g.cases().D}).Unused(context.Background(), tenant, refund)
	if err != nil || len(kept) != 1 || kept[0].TaughtBy != approver {
		t.Fatalf("the correction kept is %+v (%v)", kept, err)
	}
	checkTeachRefused(t, g, correction)
}

// checkTeachRefused refuses a correction on a guard whose engine is not mounted yet and on one without Momo.
func checkTeachRefused(t *testing.T, g *guard, correction string) {
	t.Helper()
	if refused := g.serve(http.MethodPost, "/api/learning/teach", correction, phasehwire.Mounting{}); refused.Code < 400 {
		t.Fatalf("a correction before the engine is mounted answered %d", refused.Code)
	}
	noMomo := g.running(t, nil, map[string]string{refund: refundPlan})
	if refused := g.serve(http.MethodPost, "/api/learning/teach", correction, noMomo); refused.Code < 400 {
		t.Fatalf("a correction on a guard without Momo answered %d", refused.Code)
	}
}

// TestMountPutsTheGateInFrontOfTheGuardedRoutes mounts every route on a server whose handler then builds, so no
// pattern clashes with another, and finds every route the inbox and the board serve among the routes.
func TestMountPutsTheGateInFrontOfTheGuardedRoutes(t *testing.T) {
	g := wiredGuard(t)
	api := server.New(server.Options{})
	g.w.Mount(api, phasehwire.Mounting{})
	if api.Handler() == nil {
		t.Fatal("the server built no handler")
	}
	routes := g.w.Routes(phasehwire.Mounting{})
	for _, pattern := range append(inbox.Patterns(), board.Patterns()...) {
		if routes[pattern] == nil {
			t.Errorf("%s is not a route", pattern)
		}
	}
}
