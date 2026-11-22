package momoswitch_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	momoswitch "github.com/baori-ai/baori/runtime/internal/learning/switch"
)

const (
	refundsAgent      = "refunds"
	ownerPerson       = "owner"
	setupPath         = "/api/learning/setup"
	switchPath        = "/api/learning/switch"
	reasonSwitchedOff = "switched-off"
)

func monday() time.Time { return time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC) }

type roster struct {
	agents []momoswitch.Found
	err    error
}

func (r roster) Agents(context.Context, string) ([]momoswitch.Found, error) { return r.agents, r.err }

func deps(grant learning.Grant) (momoswitch.Deps, *learningtest.Switches) {
	switches := learningtest.NewSwitches()
	jira := "jira"
	return momoswitch.Deps{
		Entitlement: learningtest.Entitlement{Grant: grant}, Switches: switches,
		Roster: roster{agents: []momoswitch.Found{
			{Agent: refundsAgent, Approvers: []string{"approve-lessons"}}, {Agent: "triage", Approvers: []string{"owner"}},
		}},
		Settings: learning.Settings{
			Agents: learning.AgentList{All: true}, Schedule: learning.Schedule{Day: "monday", Hour: 9, Zone: "UTC"},
			BudgetShare: 0.1, Tickets: &jira,
		},
		Now: monday,
	}, switches
}

func granted() learning.Grant { return learning.Grant{Allowed: true, Reason: learning.GrantGranted} }

// @obligation AC-83
// TestNoGrantDisablesTheSwitchAndSpendsNothing opens the switch with no grant, an unsigned and an expired snapshot,
// each with Momo switched on beforehand, and lets the week turn.
func TestNoGrantDisablesTheSwitchAndSpendsNothing(t *testing.T) {
	for reason, said := range map[string]string{
		learning.GrantNoGrant: "not licensed", learning.GrantSnapshotUnsigned: "could not be verified",
		learning.GrantSnapshotExpired: "out of date",
	} {
		d, switches := deps(learning.Grant{Reason: reason})
		on := learning.Switch{Agent: learning.EveryAgent, On: true, By: ownerPerson}
		if err := switches.Set(context.Background(), "t", on); err != nil {
			t.Fatal(err)
		}
		checkSwitchShowsOff(t, d, reason, said)
		checkWeekStaysOff(t, d, reason)
	}
}

// checkSwitchShowsOff finds the switch disabled with its reason, and not on, when the grant is missing.
func checkSwitchShowsOff(t *testing.T, d momoswitch.Deps, reason, said string) {
	t.Helper()
	state, err := d.Status(context.Background(), "t")
	if err != nil || !state.Disabled || state.Reason != reason || !strings.Contains(state.Why, said) ||
		state.On || state.Done {
		t.Errorf("%s: the switch shows %+v %v", reason, state, err)
	}
}

// checkWeekStaysOff finds the week not planned to run, with no agent and no share spent.
func checkWeekStaysOff(t *testing.T, d momoswitch.Deps, reason string) {
	t.Helper()
	plan, err := d.Scheduled(context.Background(), "t")
	if err != nil || plan.Run || len(plan.Agents) != 0 || plan.Share != 0 || plan.Reason != reason {
		t.Errorf("%s: the week turned to %+v %v", reason, plan, err)
	}
}

// @obligation AC-83
// TestAGrantedWeekRunsOnTheScheduleForTheAgentsSwitchedOn plans the week with a grant, off schedule and with no agent.
func TestAGrantedWeekRunsOnTheScheduleForTheAgentsSwitchedOn(t *testing.T) {
	ctx := context.Background()
	d, switches := deps(granted())
	if plan, _ := d.Scheduled(ctx, "t"); plan.Run || plan.Reason != reasonSwitchedOff {
		t.Errorf("no agent switched on gave %+v", plan)
	}
	_ = switches.Set(ctx, "t", learning.Switch{Agent: refundsAgent, On: true, By: ownerPerson})
	plan, err := d.Scheduled(ctx, "t")
	if err != nil || !plan.Run || len(plan.Agents) != 1 || plan.Agents[0] != refundsAgent || plan.Share != 0.1 {
		t.Errorf("the week gave %+v %v", plan, err)
	}
	checkOutsideTheRun(t, &d)
	due := learning.Schedule{Day: "Monday", Hour: 14, Zone: "Asia/Tokyo"}
	tokyoMonday := time.Date(2026, 11, 23, 5, 0, 0, 0, time.UTC)
	if ok, _ := momoswitch.Due(due, tokyoMonday); !ok {
		t.Error("a Monday 14:00 in Tokyo was not due at 05:00 UTC")
	}
}

// checkOutsideTheRun finds the week not run for an agent outside the list, on a Tuesday and in an unknown zone.
func checkOutsideTheRun(t *testing.T, d *momoswitch.Deps) {
	t.Helper()
	ctx := context.Background()
	d.Settings.Agents = learning.AgentList{Names: []string{"triage"}}
	if plan, _ := d.Plan(ctx, "t"); plan.Run {
		t.Errorf("an agent outside the list ran: %+v", plan)
	}
	d.Now = func() time.Time { return monday().Add(24 * time.Hour) }
	if plan, _ := d.Scheduled(ctx, "t"); plan.Run || plan.Reason != "not-due" {
		t.Errorf("a Tuesday ran: %+v", plan)
	}
	d.Settings.Schedule.Zone = "Nowhere/Land"
	if _, err := d.Scheduled(ctx, "t"); err == nil {
		t.Error("an unknown zone was taken")
	}
}

// @obligation AC-86
// TestTheBudgetShareIsCappedAtTenPercent asks for more, less and nothing.
func TestTheBudgetShareIsCappedAtTenPercent(t *testing.T) {
	for asked, want := range map[float64]float64{0.5: 0.1, 0.1: 0.1, 0.05: 0.05, 0: 0.1, -1: 0.1} {
		if got := momoswitch.CapShare(asked); got != want {
			t.Errorf("a share of %v gave %v, want %v", asked, got, want)
		}
	}
}

func handler(d momoswitch.Deps, person string) http.Handler {
	return momoswitch.Handler(d, momoswitch.Console{
		Who: func(*http.Request) (string, bool) { return person, person != "" },
	})
}

func send(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body)))
	return rec
}

func stateOf(t *testing.T, rec *httptest.ResponseRecorder) momoswitch.State {
	t.Helper()
	var state momoswitch.State
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatalf("the answer %q is not a state: %v", rec.Body.String(), err)
	}
	return state
}

func codeOf(rec *httptest.ResponseRecorder) string {
	var body map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return body["code"]
}

// @obligation AC-84
// TestSetupIsSwitchConfirmDone reads the setup, switches Momo on and reads it again: the switch, what it found and
// done, with no third screen.
func TestSetupIsSwitchConfirmDone(t *testing.T) {
	d, switches := deps(granted())
	h := handler(d, ownerPerson)
	checkSetupShows(t, stateOf(t, send(h, http.MethodGet, setupPath, "")))
	on := send(h, http.MethodPost, switchPath, `{"on":true}`)
	if on.Code != 200 || !stateOf(t, on).Done || !stateOf(t, on).On {
		t.Fatalf("switching on gave %d %s", on.Code, on.Body.String())
	}
	checkSwitchKept(t, switches)
	if one := send(h, http.MethodPost, switchPath, `{"on":false,"agent":"triage"}`); one.Code != 200 {
		t.Errorf("switching one agent off gave %d", one.Code)
	}
	off := send(h, http.MethodPost, switchPath, `{"on":false}`)
	if off.Code != 200 || stateOf(t, off).On {
		t.Errorf("switching off gave %d %s", off.Code, off.Body.String())
	}
}

// checkSetupShows finds the first setup screen: three steps, the agents and their approvers, the ticket connection
// and the consent line.
func checkSetupShows(t *testing.T, first momoswitch.State) {
	t.Helper()
	if first.Disabled || first.On || first.Done || strings.Join(first.Steps, ",") != "switch,confirm,done" ||
		len(first.Agents) != 2 || first.Agents[0].Approvers[0] != "approve-lessons" || first.Tickets != "jira" ||
		!strings.Contains(first.Consent, "responsible for any consent") {
		t.Fatalf("the setup shows %+v", first)
	}
}

// checkSwitchKept finds the all-agents switch kept on by the owner on the injected Monday.
func checkSwitchKept(t *testing.T, switches *learningtest.Switches) {
	t.Helper()
	got, _ := switches.Get(context.Background(), "default", refundsAgent)
	if !got.On || got.By != ownerPerson || !got.At.Equal(monday()) {
		t.Errorf("the switch kept %+v", got)
	}
}

// @obligation AC-84
// TestTheSwitchRefusesWhatItShould covers no person, a bad body, an unknown agent, switching on with no grant and a
// failing roster or switch store.
func TestTheSwitchRefusesWhatItShould(t *testing.T) {
	d, _ := deps(granted())
	checkRefusedRequests(t, d)
	checkNoGrantSwitch(t)
	checkFailingSources(t, d)
}

// checkRefusedRequests finds each request refused with its status and code: no person, no sign-in, a bad body and an
// unknown agent.
func checkRefusedRequests(t *testing.T, d momoswitch.Deps) {
	t.Helper()
	noPerson := send(handler(d, ""), http.MethodPost, switchPath, `{"on":true}`)
	if noPerson.Code != 401 || codeOf(noPerson) != "not-signed-in" {
		t.Errorf("no person gave %d", noPerson.Code)
	}
	noSignIn := send(momoswitch.Handler(d, momoswitch.Console{}), http.MethodPost, switchPath, `{"on":true}`)
	if noSignIn.Code != 401 {
		t.Errorf("no sign-in at all gave %d", noSignIn.Code)
	}
	badBody := send(handler(d, ownerPerson), http.MethodPost, switchPath, `nope`)
	if badBody.Code != 400 || codeOf(badBody) != "bad-request" {
		t.Errorf("a bad body gave %d", badBody.Code)
	}
	ghost := send(handler(d, ownerPerson), http.MethodPost, switchPath, `{"on":true,"agent":"ghost"}`)
	if ghost.Code != 400 || codeOf(ghost) != "unknown-agent" {
		t.Errorf("an unknown agent gave %d", ghost.Code)
	}
}

// checkNoGrantSwitch finds switching on refused with no grant and kept off, while switching off still answers.
func checkNoGrantSwitch(t *testing.T) {
	t.Helper()
	denied, switches := deps(learning.Grant{Reason: learning.GrantNoGrant})
	rec := send(handler(denied, ownerPerson), http.MethodPost, switchPath, `{"on":true}`)
	if rec.Code != 403 || codeOf(rec) != "no-grant" {
		t.Errorf("switching on with no grant gave %d %s", rec.Code, rec.Body.String())
	}
	if got, _ := switches.Get(context.Background(), "default", refundsAgent); got.On {
		t.Error("a refused switch was kept")
	}
	if off := send(handler(denied, ownerPerson), http.MethodPost, switchPath, `{"on":false}`); off.Code != 200 {
		t.Errorf("switching off with no grant gave %d", off.Code)
	}
}

// checkFailingSources finds a failing roster and a failing switch store reported as a server error, not hidden.
func checkFailingSources(t *testing.T, d momoswitch.Deps) {
	t.Helper()
	broken := d
	broken.Roster = roster{err: errors.New("unreadable")}
	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, setupPath, ""}, {http.MethodPost, switchPath, `{"on":true,"agent":"refunds"}`},
	} {
		if rec := send(handler(broken, ownerPerson), c.method, c.path, c.body); rec.Code != 500 {
			t.Errorf("%s %s with a failing roster gave %d", c.method, c.path, rec.Code)
		}
	}
	failing := d
	failing.Switches = brokenSwitches{}
	rec := send(handler(failing, ownerPerson), http.MethodPost, switchPath, `{"on":true}`)
	if rec.Code != 500 || codeOf(rec) != "switch-failed" {
		t.Errorf("a failing switch store gave %d", rec.Code)
	}
	if _, err := failing.Status(context.Background(), "t"); err == nil {
		t.Error("a failing switch store gave a status")
	}
	partly := d
	partly.Switches = partlyBroken{Switches: learningtest.NewSwitches()}
	if _, err := partly.Status(context.Background(), "t"); err == nil {
		t.Error("an agent whose switch cannot be read gave a status")
	}
}

type brokenSwitches struct{}

func (brokenSwitches) Get(context.Context, string, string) (learning.Switch, error) {
	return learning.Switch{}, errors.New("unreadable")
}

func (brokenSwitches) Set(context.Context, string, learning.Switch) error {
	return errors.New("unwritable")
}

type partlyBroken struct{ learning.Switches }

func (p partlyBroken) Get(ctx context.Context, tenant, agent string) (learning.Switch, error) {
	if agent != learning.EveryAgent {
		return learning.Switch{}, errors.New("unreadable")
	}
	return p.Switches.Get(ctx, tenant, agent)
}

// @obligation AC-83
// TestMomoReadyIsOfferedToMomoAlone calls the tool as Momo and as another agent, with and without a grant.
func TestMomoReadyIsOfferedToMomoAlone(t *testing.T) {
	reg := builtin.New()
	d, switches := deps(granted())
	if err := momoswitch.Register(reg, d); err != nil {
		t.Fatal(err)
	}
	if err := momoswitch.Register(reg, d); err == nil {
		t.Error("momo.ready registered twice")
	}
	_ = switches.Set(context.Background(), "default", learning.Switch{Agent: learning.EveryAgent, On: true})
	tool := reg.Tools()[0]
	other := builtin.WithCaller(context.Background(), builtin.Caller{Tenant: "default", Agent: refundsAgent})
	if _, err := reg.Call(other, tool, nil); !errors.Is(err, builtin.ErrNotOffered) {
		t.Errorf("another agent reached momo.ready: %v", err)
	}
	asMomo := builtin.WithCaller(context.Background(), builtin.Caller{Tenant: "default", Agent: momoswitch.Agent})
	got, err := reg.Call(asMomo, tool, nil)
	plan, ok := got.(momoswitch.Plan)
	if err != nil || !ok || !plan.Run || len(plan.Agents) != 2 {
		t.Errorf("momo.ready gave %+v %v", got, err)
	}
}

// @obligation AC-84
// TestTheSetupSaysTheConsoleWhenNoTicketConnectionIsSet reads the plain words of a development grant, the default
// clock and a plan whose agents cannot be read.
func TestTheSetupSaysTheConsoleWhenNoTicketConnectionIsSet(t *testing.T) {
	d, _ := deps(learning.Grant{Allowed: true, Reason: learning.GrantDev})
	d.Settings.Tickets, d.Now = nil, nil
	state, err := d.Status(context.Background(), "t")
	if err != nil || state.Tickets != momoswitch.ConsoleTickets || state.Disabled ||
		!strings.Contains(state.Why, "development") {
		t.Errorf("the setup shows %+v %v", state, err)
	}
	empty := ""
	d.Settings.Tickets = &empty
	if state, _ = d.Status(context.Background(), "t"); state.Tickets != momoswitch.ConsoleTickets {
		t.Errorf("an empty connection shows %q", state.Tickets)
	}
	if momoswitch.Why(learning.GrantGranted) != "" {
		t.Error("a granted switch has a reason to be off")
	}
	d.Roster = roster{err: errors.New("unreadable")}
	if _, err := d.Plan(context.Background(), "t"); err == nil {
		t.Error("a plan with no readable agents was made")
	}
}
