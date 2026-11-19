package wakes_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

var errBroken = errors.New("broken")

type skip struct {
	at     time.Time
	reason string
}

type starter struct {
	routes  []entries.Route
	going   bool
	fails   error
	started int
	skipped []skip
}

func (s *starter) Routes() []entries.Route { return s.routes }

func (s *starter) StartScheduled(entries.Route) error {
	if s.fails != nil {
		return s.fails
	}
	s.started++
	return nil
}

func (s *starter) Skip(_ entries.Route, at time.Time, reason string) {
	s.skipped = append(s.skipped, skip{at: at, reason: reason})
}

func (s *starter) StillGoing(entries.Route) bool { return s.going }

type sweeper struct {
	swept int
	fails error
}

func (s *sweeper) ExpireDue() error {
	s.swept++
	return s.fails
}

type brokenClaims struct{}

func (brokenClaims) ClaimRepeat(store.Repeat, time.Time) (store.Repeat, bool, error) {
	return store.Repeat{}, false, errBroken
}

func (brokenClaims) ForgetRepeat(string, string, time.Time) error { return nil }

func slot() time.Time {
	return time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
}

const (
	hourlyUTC = "hourly UTC"
	utc       = "UTC"
	agent     = "refund"
)

func hourly(kind string) entries.Route {
	return entries.Route{
		Kind: kind, Set: "policies", Agent: agent, Address: hourlyUTC,
		Schedule: &entries.Schedule{Cadence: "hourly", Zone: utc},
	}
}

type rig struct {
	starter  *starter
	sweeper  *sweeper
	recorder *wakestest.Recorder
	claims   *memory.Store
	logs     *bytes.Buffer
	now      time.Time
	held     []entries.Route
	unread   error
}

func newRig(routes ...entries.Route) *rig {
	return &rig{
		starter: &starter{routes: routes}, sweeper: &sweeper{}, recorder: &wakestest.Recorder{},
		claims: memory.New(), logs: &bytes.Buffer{}, now: slot().Add(5 * time.Second),
	}
}

func (r *rig) handler() wakes.Handler {
	return wakes.Handler{
		Sweep: r.sweeper, Starter: r.starter, Claims: r.claims, Scheduler: r.recorder,
		Now: func() time.Time { return r.now }, Logger: slog.New(slog.NewJSONHandler(r.logs, nil)),
		Table: func() (*entries.Table, error) {
			if r.unread != nil {
				return nil, r.unread
			}
			return &entries.Table{Routes: append(append([]entries.Route{}, r.starter.routes...), r.held...)}, nil
		},
	}
}

func (r *rig) route(at time.Time) (string, error) {
	return r.handler().Handle(context.Background(), wakes.Wake{
		Kind: wakes.KindRoute, Name: wakes.RouteName(r.starter.routes[0]), At: at,
	})
}

func TestAC102AnHourlyWakeHalfAnHourLateStartsAndOneAnHourAndAHalfLateIsMissed(t *testing.T) {
	cases := []struct {
		name    string
		late    time.Duration
		outcome string
		started int
		skipped string
	}{
		{"on time", 5 * time.Second, wakes.OutcomeStarted, 1, ""},
		{"30 minutes late", 30 * time.Minute, wakes.OutcomeStarted, 1, ""},
		{"90 minutes late", 90 * time.Minute, wakes.OutcomeMissed, 0, scheduler.Missed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(hourly(entries.KindSchedule))
			r.now = slot().Add(tc.late)
			outcome, err := r.route(slot())
			if outcome != tc.outcome || err != nil || r.starter.started != tc.started {
				t.Fatalf("got %s, %v and %d started", outcome, err, r.starter.started)
			}
			if tc.skipped != "" && (len(r.starter.skipped) != 1 || r.starter.skipped[0].reason != tc.skipped ||
				!r.starter.skipped[0].at.Equal(slot())) {
				t.Errorf("got the skips %+v, want one missed at the slot()", r.starter.skipped)
			}
		})
	}
}

func TestAC103AWakeOffItsCadenceOrTooFarAheadIsRefusedAndClaimsNothing(t *testing.T) {
	cases := []struct {
		name string
		at   time.Time
		now  time.Time
	}{
		{"off the cadence", slot().Add(30 * time.Minute), slot().Add(31 * time.Minute)},
		{"a second off", slot().Add(time.Second), slot().Add(time.Minute)},
		{"three minutes ahead", slot(), slot().Add(-3 * time.Minute)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(hourly(entries.KindSchedule))
			r.now = tc.now
			outcome, err := r.route(tc.at)
			if outcome != wakes.OutcomeRefused || err == nil || r.starter.started != 0 {
				t.Fatalf("got %s and %v", outcome, err)
			}
			key := wakes.RouteName(r.starter.routes[0]) + "@" + tc.at.Format(time.RFC3339)
			if _, found, _ := r.claims.Repeat(wakes.ClaimScope, key, r.now); found {
				t.Error("a refused wake claimed its time")
			}
		})
	}
	r := newRig(hourly(entries.KindSchedule))
	r.now = slot().Add(-time.Minute)
	if outcome, err := r.route(slot()); outcome != wakes.OutcomeStarted || err != nil {
		t.Errorf("a wake a minute ahead got %s and %v, want it started", outcome, err)
	}
}

func TestAC84AC85ARepeatedDeliveryIsADuplicateAndARouteStillGoingIsAnOverlap(t *testing.T) {
	for _, kind := range []string{entries.KindSchedule, entries.KindSync} {
		t.Run(kind, func(t *testing.T) {
			r := newRig(hourly(kind))
			first, _ := r.route(slot())
			again, err := r.route(slot())
			if first != wakes.OutcomeStarted || again != wakes.OutcomeDuplicate || err != nil || r.starter.started != 1 {
				t.Fatalf("got %s then %s (%v), %d started", first, again, err, r.starter.started)
			}
			overlapsAtTheNextSlot(t, r)
		})
	}
}

func overlapsAtTheNextSlot(t *testing.T, r *rig) {
	t.Helper()
	r.starter.going = true
	r.now = slot().Add(time.Hour)
	outcome, err := r.route(slot().Add(time.Hour))
	if outcome != wakes.OutcomeOverlap || err != nil || len(r.starter.skipped) != 1 ||
		r.starter.skipped[0].reason != scheduler.Overlap || r.starter.started != 1 {
		t.Fatalf("got %s (%v), skips %+v", outcome, err, r.starter.skipped)
	}
}

func TestAC84ARemovedRouteCancelsItsOwnWakeAndOnlyARouteWakeIsCancelled(t *testing.T) {
	r := newRig(hourly(entries.KindSchedule))
	gone := wakes.Wake{Kind: wakes.KindRoute, Name: wakes.RoutePrefix + "gone", At: slot()}
	outcome, err := r.handler().Handle(context.Background(), gone)
	cancels := r.recorder.Of(wakestest.VerbCancel)
	if outcome != wakes.OutcomeCancelled || err != nil || len(cancels) != 1 || cancels[0].Wake.Name != gone.Name {
		t.Fatalf("got %s (%v) and the cancels %+v", outcome, err, cancels)
	}
	onlyRouteWakesAreCancelled(t, r)
	r.recorder.FailWith(func(wakestest.Call) error { return errBroken })
	if outcome, err := r.handler().Handle(context.Background(), gone); outcome != wakes.OutcomeFailed || err == nil {
		t.Errorf("a cancel that failed got %s and %v", outcome, err)
	}
}

func onlyRouteWakesAreCancelled(t *testing.T, r *rig) {
	t.Helper()
	for _, name := range []string{"expire-approval_1", "park-run_1", wakes.DailyName} {
		outcome, err := r.handler().Handle(context.Background(), wakes.Wake{Kind: wakes.KindRoute, Name: name, At: slot()})
		if outcome != wakes.OutcomeRefused || err == nil {
			t.Errorf("a route wake named %s got %s and %v", name, outcome, err)
		}
	}
	if len(r.recorder.Of(wakestest.VerbCancel)) != 1 {
		t.Error("a wake that is not a route wake was cancelled")
	}
}

func TestAStartThatFailsLetsItsClaimGoSoTheRetryStarts(t *testing.T) {
	r := newRig(hourly(entries.KindSchedule))
	r.starter.fails = errBroken
	if outcome, err := r.route(slot()); outcome != wakes.OutcomeFailed || !errors.Is(err, errBroken) {
		t.Fatalf("got %s and %v", outcome, err)
	}
	r.starter.fails = nil
	if outcome, err := r.route(slot()); outcome != wakes.OutcomeStarted || err != nil {
		t.Fatalf("the retry got %s and %v", outcome, err)
	}
	broken := r.handler()
	broken.Claims = brokenClaims{}
	wake := wakes.Wake{Kind: wakes.KindRoute, Name: wakes.RouteName(r.starter.routes[0]), At: slot()}
	if outcome, err := broken.Handle(context.Background(), wake); outcome != wakes.OutcomeFailed || err == nil {
		t.Errorf("a claim that failed got %s and %v", outcome, err)
	}
}

func TestASweepWakeRunsTheSweepAndASweepThatFailsIsFailed(t *testing.T) {
	r := newRig()
	daily, _ := wakes.Daily()
	daily.At = slot()
	if outcome, err := r.handler().Handle(context.Background(), daily); outcome != wakes.OutcomeSwept || err != nil {
		t.Fatalf("got %s and %v", outcome, err)
	}
	r.sweeper.fails = errBroken
	if outcome, err := r.handler().Handle(context.Background(), daily); outcome != wakes.OutcomeFailed || err == nil {
		t.Fatalf("got %s and %v", outcome, err)
	}
	if r.sweeper.swept != 2 {
		t.Errorf("swept %d times", r.sweeper.swept)
	}
}

func TestAC110EveryWakeLogsOneLineWithItsKindNameRouteTimeAndOutcome(t *testing.T) {
	r := newRig(hourly(entries.KindSchedule))
	_, _ = r.route(slot())
	_, _ = r.route(slot().Add(30 * time.Minute))
	lines := strings.Split(strings.TrimSpace(r.logs.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines: %s", len(lines), r.logs.String())
	}
	for i, want := range []struct{ level, outcome string }{{"INFO", "started"}, {"ERROR", "refused"}} {
		var line map[string]any
		if err := json.Unmarshal([]byte(lines[i]), &line); err != nil {
			t.Fatal(err)
		}
		if line["level"] != want.level || line["outcome"] != want.outcome || line["kind"] != wakes.KindRoute ||
			line["wake"] != wakes.RouteName(r.starter.routes[0]) || line["route"] != "schedule hourly UTC" ||
			line["at"] == "" {
			t.Errorf("line %d is %v", i, line)
		}
	}
}

func TestArmRoutesArmsTheDailySweepAndEveryTimedRouteAndNamesEachFailure(t *testing.T) {
	recorder := &wakestest.Recorder{}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	routes := []entries.Route{hourly(entries.KindSchedule), hourly(entries.KindSync), {Kind: entries.KindHTTP}}
	if err := wakes.ArmRoutes(context.Background(), recorder, routes, logger); err != nil {
		t.Fatal(err)
	}
	repeats := recorder.Of(wakestest.VerbRepeat)
	if len(repeats) != 3 || repeats[0].Wake.Name != wakes.DailyName || repeats[1].Wake.Kind != wakes.KindRoute {
		t.Fatalf("got %+v", repeats)
	}
	recorder.FailWith(func(wakestest.Call) error { return errBroken })
	err := wakes.ArmRoutes(context.Background(), recorder, routes, logger)
	if err == nil || !strings.Contains(err.Error(), wakes.DailyName) ||
		!strings.Contains(logs.String(), wakes.RouteName(routes[0])) || !strings.Contains(logs.String(), "wake not armed") {
		t.Errorf("got %v and the log %s", err, logs.String())
	}
}

// reminder is a sweeper that also runs a reminder by its step key.
type reminder struct {
	sweeper
	keys  []wakes.StepKey
	fails error
}

func (r *reminder) Remind(key wakes.StepKey) error {
	r.keys = append(r.keys, key)
	return r.fails
}

func TestAC32ACheckBackWakeRunsItsReminderByKeyAndSweepsNothing(t *testing.T) {
	r := newRig()
	held := &reminder{}
	h := r.handler()
	h.Sweep = held
	wake := wakes.ForCheckBack("run_1", "verify", 2, slot())
	if outcome, err := h.Handle(context.Background(), wake); outcome != wakes.OutcomeSwept || err != nil {
		t.Fatalf("the reminder gave %s %v", outcome, err)
	}
	if len(held.keys) != 1 || *wake.Step != held.keys[0] || held.swept != 0 {
		t.Errorf("reminded %+v and swept %d", held.keys, held.swept)
	}
	held.fails = errBroken
	if outcome, err := h.Handle(context.Background(), wake); outcome != wakes.OutcomeFailed || err == nil {
		t.Errorf("a failed reminder gave %s %v", outcome, err)
	}
}
