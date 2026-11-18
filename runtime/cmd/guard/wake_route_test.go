package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

func scheduleRoute(agent string) string {
	return `{"kind":"schedule","address":"hourly UTC","agent":"` + agent + `","file":"entries/agents.ts",` +
		`"auth":{"kind":"api-key"},"public":false,"schedule":{"cadence":"hourly","zone":"UTC"}}`
}

func hourlyOf(agent string) entries.Route {
	return entries.Route{Kind: entries.KindSchedule, Address: "hourly UTC", Agent: agent}
}

// served runs guard serve until it answers, then stops it, and gives what serve returned.
func (g *wakeGuard) served() error {
	g.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	listener := listen(g.t)
	url := "http://" + listener.Addr().String()
	var owner sync.WaitGroup
	done := make(chan error, 1)
	owner.Go(func() { done <- serve(ctx, listener, g.serving()) })
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url+"/api/agents", http.NoBody)
	if err != nil {
		g.t.Fatal(err)
	}
	if answer, err := http.DefaultClient.Do(request); err == nil {
		_ = answer.Body.Close()
	}
	cancel()
	owner.Wait()
	return <-done
}

func (g *wakeGuard) runsOf(agent string) map[string]int {
	g.t.Helper()
	var runs []store.Run
	var err error
	g.kept(func(held store.Store) { runs, err = held.Runs("") })
	if err != nil {
		g.t.Fatal(err)
	}
	counted := map[string]int{}
	for _, run := range runs {
		if run.Agent == agent {
			counted[run.Status]++
		}
	}
	return counted
}

func (g *wakeGuard) routeWake(agent string, at time.Time) wakes.Wake {
	return wakes.Wake{Kind: wakes.KindRoute, Name: wakes.RouteName(hourlyOf(agent)), At: at}
}

func TestAC84ServeArmsTheScheduleAndGuardWakeStartsItOnceRecordsAnOverlapAndCancelsAWakeOfARemovedRoute(t *testing.T) {
	g := newWakeGuard(t, map[string]string{nudgedAgent: nudgedPlan}, routesOf(scheduleRoute(nudgedAgent)))
	if err := g.served(); err != nil {
		t.Fatal(err)
	}
	repeats := g.recorder.Of(wakestest.VerbRepeat)
	if len(repeats) != 2 || repeats[0].Wake.Name != wakes.DailyName ||
		repeats[1].Wake != g.routeWake(nudgedAgent, time.Time{}) {
		t.Fatalf("serve armed %+v, want the daily sweep and the schedule", repeats)
	}
	firesOnceAtEachSlot(t, g)
	writeFile(t, ".baori/entries.json", routesOf(nudgedRoute))
	outcome, err := g.wake(g.routeWake(nudgedAgent, slotAt(14)), slotAt(14))
	if outcome != wakes.OutcomeCancelled || err != nil {
		t.Fatalf("the wake of a removed route gave %s and %v", outcome, err)
	}
	cancels := g.recorder.Of(wakestest.VerbCancel)
	if len(cancels) != 1 || cancels[0].Wake.Name != repeats[1].Wake.Name {
		t.Errorf("got the cancels %+v", cancels)
	}
}

func firesOnceAtEachSlot(t *testing.T, g *wakeGuard) {
	t.Helper()
	steps := []struct {
		at, now time.Time
		want    string
	}{
		{slotAt(10), slotAt(10).Add(5 * time.Second), wakes.OutcomeStarted},
		{slotAt(10), slotAt(10).Add(time.Minute), wakes.OutcomeDuplicate},
		{slotAt(11), slotAt(11).Add(5 * time.Second), wakes.OutcomeOverlap},
		{slotAt(12), slotAt(13).Add(30 * time.Minute), wakes.OutcomeMissed},
	}
	for _, step := range steps {
		if outcome, err := g.wake(g.routeWake(nudgedAgent, step.at), step.now); outcome != step.want || err != nil {
			t.Fatalf("the wake at %v gave %s and %v, want %s", step.at, outcome, err, step.want)
		}
	}
	if got := g.runsOf(nudgedAgent); got[store.RunWaiting] != 1 || got[store.RunSkipped] != 2 {
		t.Fatalf("got the runs %v, want one waiting and two skipped", got)
	}
}

func TestAC103AC110ARefusedWakeExitsNonZeroStartsNothingAndLogsItsOutcome(t *testing.T) {
	g := newWakeGuard(t, map[string]string{nudgedAgent: nudgedPlan}, routesOf(scheduleRoute(nudgedAgent)))
	cases := []struct{ at, now time.Time }{
		{slotAt(10).Add(30 * time.Minute), slotAt(10).Add(31 * time.Minute)},
		{slotAt(12), slotAt(12).Add(-3 * time.Minute)},
	}
	for _, tc := range cases {
		outcome, err := g.wake(g.routeWake(nudgedAgent, tc.at), tc.now)
		if outcome != wakes.OutcomeRefused || err == nil {
			t.Errorf("the wake at %v gave %s and %v", tc.at, outcome, err)
		}
	}
	if got := g.runsOf(nudgedAgent); len(got) != 0 {
		t.Errorf("a refused wake started %v", got)
	}
	logged := g.logs.String()
	for _, want := range []string{
		`"msg":"wake handled"`, `"outcome":"refused"`, `"kind":"route"`,
		`"route":"schedule hourly UTC"`, `"at":"2026-11-18T10:30:00Z"`, `"wake":"route-`,
	} {
		if !strings.Contains(logged, want) {
			t.Errorf("the log lacks %s: %s", want, logged)
		}
	}
}

func TestAC85AScheduledSyncFiresThroughGuardWakeOnceForARepeatedDelivery(t *testing.T) {
	sync := `{"kind":"sync","set":"policies","address":"hourly UTC","agent":"refund","file":"entries/sync.ts",` +
		`"auth":{"kind":"api-key"},"public":false,"schedule":{"cadence":"hourly","zone":"UTC"}}`
	g := newWakeGuard(t, map[string]string{refundAgent: string(refundPlan(t))}, routesOf(sync))
	writeFile(t, "knowledge/policies/returns.md", "# Returns\n\nWithin 30 days.\n")
	if err := g.served(); err != nil {
		t.Fatal(err)
	}
	route := entries.Route{Kind: entries.KindSync, Set: policiesSet, Address: "hourly UTC", Agent: refundAgent}
	wake := wakes.Wake{Kind: wakes.KindRoute, Name: wakes.RouteName(route), At: slotAt(10)}
	if repeats := g.recorder.Of(wakestest.VerbRepeat); len(repeats) != 2 || repeats[1].Wake.Name != wake.Name {
		t.Fatalf("serve armed %+v", repeats)
	}
	first, err := g.wake(wake, slotAt(10))
	again, againErr := g.wake(wake, slotAt(10).Add(time.Minute))
	if first != wakes.OutcomeStarted || again != wakes.OutcomeDuplicate || errors.Join(err, againErr) != nil {
		t.Fatalf("got %s then %s (%v, %v)", first, again, err, againErr)
	}
	if synced := strings.Count(g.logs.String(), `"trigger":"schedule"`); synced != 1 {
		t.Errorf("the set synced %d times: %s", synced, g.logs.String())
	}
}

func TestAC86TheInsideDefaultArmsNothingAndItsLoopExpiresTheApproval(t *testing.T) {
	g := newWakeGuard(t, map[string]string{"timed": timedPlan}, timedRoute)
	g.options.wakes = wakesInside
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	listener := listen(t)
	url := "http://" + listener.Addr().String()
	var owner sync.WaitGroup
	owner.Go(func() { _ = serve(ctx, listener, g.serving()) })
	defer owner.Wait()
	defer cancel()
	started := post(ctx, t, url+"/api/runs", `{"agent":"timed"}`)
	runID := strings.Split(strings.Split(started, `"runId":"`)[1], `"`)[0]
	g.clock.Set(slotAt(10))
	stream := get(ctx, t, url+"/api/runs/"+runID+"/events")
	if !strings.Contains(stream, "approval.expired") || len(g.recorder.Calls()) != 0 ||
		!strings.Contains(g.logs.String(), "no wakes are armed") {
		t.Errorf("got %s and the calls %+v", stream, g.recorder.Calls())
	}
}

func TestAC106ServeStopsWhenTheDailySweepIsNotArmedAndKeepsServingWhenAReloadArmFails(t *testing.T) {
	g := newWakeGuard(t, map[string]string{nudgedAgent: nudgedPlan}, routesOf(scheduleRoute(nudgedAgent)))
	g.recorder.FailWith(func(call wakestest.Call) error {
		return &wakes.Refusal{Status: 403, Code: "AccessDeniedException", Action: "POST /schedules/" + call.Wake.Name}
	})
	if err := g.served(); err == nil || !strings.Contains(err.Error(), wakes.DailyName) ||
		!strings.Contains(err.Error(), "AccessDeniedException") {
		t.Fatalf("serve gave %v, want it stopped naming the daily sweep", err)
	}
	g.recorder.FailWith(nil)
	s := g.serving()
	_, e, api, err := start(context.Background(), &s)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	defer func() { _ = s.kept.Close() }()
	g.recorder.FailWith(func(call wakestest.Call) error {
		if call.Wake.Kind == wakes.KindRoute {
			return errors.New("throttled")
		}
		return nil
	})
	if w := apiPost(api.Handler(), "/api/reload", ""); w.Code != 200 {
		t.Fatalf("the reload gave %d %s", w.Code, w.Body.String())
	}
	logged := g.logs.String()
	if !strings.Contains(logged, "wake not armed") || !strings.Contains(logged, "schedule hourly UTC") ||
		!strings.Contains(logged, wakes.RouteName(hourlyOf(nudgedAgent))) {
		t.Errorf("the failed reload arm was not logged: %s", logged)
	}
}

func wakeSettings() map[string]string {
	return map[string]string{
		keyRegion: "eu-west-1", "AWS_ACCESS_KEY_ID": "AKID", "AWS_SECRET_ACCESS_KEY": "secret", keyGroup: "baori",
		keyTarget: "arn:aws:lambda:eu-west-1:1:function:wake", keyRole: "arn:aws:iam::1:role/wakes",
	}
}

func TestAC105EachMissingSettingIsNamedAndServeAndGuardWakeArmNothing(t *testing.T) {
	full := wakeSettings()
	names := []string{keyRegion, "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", keyGroup, keyTarget, keyRole}
	for _, missing := range names {
		s := serving{options: serveOptions{wakes: wakesEventBridge}, logger: discard(), env: without(full, missing)}
		if _, err := wakesOf(s); err == nil || !strings.Contains(err.Error(), missing) {
			t.Errorf("with %s unset got %v", missing, err)
		}
	}
	g := newWakeGuard(t, map[string]string{nudgedAgent: nudgedPlan}, routesOf(nudgedRoute))
	g.recorder = nil
	if err := g.served(); err == nil || !strings.Contains(err.Error(), keyGroup) {
		t.Errorf("serve with no settings gave %v", err)
	}
	outcome, err := g.wake(wakes.Wake{Kind: wakes.KindSweep, Name: wakes.DailyName}, slotAt(9))
	if err == nil || outcome != wakes.OutcomeFailed {
		t.Errorf("guard wake with no settings gave %s and %v", outcome, err)
	}
}

func TestAC104TheEndpointIsRefusedOnPlainHttpBeyondThisMachine(t *testing.T) {
	cases := map[string]bool{
		"http://scheduler.example.com": false, "http://127.0.0.1:4566": true, "https://scheduler.example.com": true,
	}
	for endpoint, ok := range cases {
		var logs bytes.Buffer
		s := serving{
			options: serveOptions{wakes: wakesEventBridge}, logger: slogTo(&logs),
			env: with(wakeSettings(), keyEndpoint, endpoint),
		}
		driver, err := wakesOf(s)
		if ok && (err != nil || driver == nil || !strings.Contains(logs.String(), endpoint)) {
			t.Errorf("%s gave %v and the log %s", endpoint, err, logs.String())
		}
		if !ok && (err == nil || !strings.Contains(err.Error(), endpoint)) {
			t.Errorf("%s gave %v, want it refused naming the endpoint", endpoint, err)
		}
	}
}

type unreadable struct{}

func (unreadable) Read([]byte) (int, error) { return 0, errors.New("the pipe broke") }

func TestGuardWakeNamesAFlagAWakeItCannotReadAndSettingsItLacks(t *testing.T) {
	inProject(t, "storage/\n")
	cases := []struct {
		args []string
		in   io.Reader
		want string
	}{
		{[]string{"--nowhere"}, strings.NewReader(""), "guard wake: flag provided but not defined"},
		{nil, unreadable{}, "reading the wake"},
		{nil, strings.NewReader(`{"kind":"sweep","name":"sweep-daily","at":"2026-11-18T03:00:00Z"}`), "Postgres store"},
	}
	for _, tc := range cases {
		err := runWake(context.Background(), tc.args, tc.in, discard())
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v gave %v, want %s", tc.args, err, tc.want)
		}
	}
	_, err := parseServe([]string{"--wakes=cron"})
	if err == nil || !strings.Contains(err.Error(), "inside or eventbridge") {
		t.Errorf("an unknown --wakes gave %v", err)
	}
}
