package licence_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// customer is the name of a customer's own agent, which keys.json never lists.
const customer = "refund"

// setClock is a clock a test sets, forward or back.
type setClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *setClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *setClock) Set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = at
}

// counting is a licence source that counts each read.
type counting struct {
	licence.Source
	mu    sync.Mutex
	reads int
}

func (c *counting) Licence(ctx context.Context, agent string) ([]byte, bool, error) {
	c.mu.Lock()
	c.reads++
	c.mu.Unlock()
	return c.Source.Licence(ctx, agent)
}

func (c *counting) Reads() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reads
}

// runsOver is Momo's run check over a licence folder on a clock the test sets, started at now.
func runsOver(t *testing.T, kit licencetest.Kit, dir string, now time.Time) (*licence.Runs, *setClock) {
	t.Helper()
	clock := &setClock{at: now}
	return licence.NewRuns(kit.Keys(t), licence.Folder{Dir: dir}, licence.ModeGuard, licence.NewClock(clock.Now, dir)),
		clock
}

func planOf(agent string) *plan.Plan {
	return &plan.Plan{Plan: 1, Agent: agent, Version: "1.0.0"}
}

// refusedWith fails the test unless err is a licence refusal with the reason and a next step.
func refusedWith(t *testing.T, name string, err error, reason string) {
	t.Helper()
	var refused *licence.RefusedError
	if !errors.Is(err, licence.ErrRefused) || !errors.As(err, &refused) || refused.Reason != reason ||
		refused.Sentence == "" || err.Error() != refused.Sentence {
		t.Errorf("%s: gave %v, want a refusal %s", name, err, reason)
	}
}

// @obligation AC-40
// TestAC40AStoreAgentRunIsAdmittedUntilDay30AndNotASecondPast admits a run on an open or problem licence up to one
// second before day 30, and refuses it at exactly day 30 and one second past: no grace.
func TestAC40AStoreAgentRunIsAdmittedUntilDay30AndNotASecondPast(t *testing.T) {
	kit, issued := licencetest.New(t, licence.Momo), noon()
	for _, state := range []string{licence.AccountOpen, licence.AccountProblem} {
		dir := t.TempDir()
		kit.Hold(t, dir, kit.Licence(issued, state))
		end := issued.Add(licence.MaxDays * days)
		runs, clock := runsOver(t, kit, dir, issued)
		if err := runs.AdmitPlan(planOf(licence.Momo)); err != nil {
			t.Errorf("%s at issue: refused %v", state, err)
		}
		clock.Set(end.Add(-time.Second))
		if err := runs.AdmitPlan(planOf(licence.Momo)); err != nil {
			t.Errorf("%s one second before day 30: refused %v", state, err)
		}
		clock.Set(end)
		refusedWith(t, state+" at exactly day 30", runs.AdmitPlan(planOf(licence.Momo)), licence.ReasonEnded)
		clock.Set(end.Add(time.Second))
		refusedWith(t, state+" one second past day 30", runs.AdmitPlan(planOf(licence.Momo)), licence.ReasonEnded)
	}
}

// @obligation AC-40
// TestAC40AClosedBadlySignedOrOtherAgentsLicenceRefuses refuses a closed account, a licence not signed by Momo's own
// Eliyce key, one written for another agent, and no licence at all.
func TestAC40AClosedBadlySignedOrOtherAgentsLicenceRefuses(t *testing.T) {
	kit, other := licencetest.New(t, licence.Momo), licencetest.New(t, licence.Momo)
	forScout := kit.Licence(noon(), licence.AccountOpen)
	forScout.StoreAgentID = contract.Name("scout")
	for name, c := range map[string]struct {
		envelope []byte
		reason   string
	}{
		"a closed account":            {kit.Sign(t, kit.Licence(noon(), licence.AccountClosed)), licence.ReasonClosed},
		"a licence signed elsewhere":  {other.Sign(t, kit.Licence(noon(), licence.AccountOpen)), licence.ReasonUnsigned},
		"a licence for another agent": {kit.Sign(t, forScout), licence.ReasonWrongAgent},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "momo.json"), c.envelope, 0o600); err != nil {
			t.Fatal(err)
		}
		runs, _ := runsOver(t, kit, dir, noon().Add(time.Hour))
		refusedWith(t, name, runs.AdmitPlan(planOf(licence.Momo)), c.reason)
	}
	runs, _ := runsOver(t, kit, t.TempDir(), noon())
	refusedWith(t, "no licence", runs.AdmitPlan(planOf(licence.Momo)), licence.ReasonMissing)
	refusedWith(t, "no plan", runs.AdmitPlan(nil), licence.ReasonShape)
}

// @obligation AC-40
// TestAC40SettingTheClockBackNeverRevivesAnExpiredLicence refuses at day 30, then keeps refusing after the server's
// clock is set back, in the same process and after a restart over the same folder.
func TestAC40SettingTheClockBackNeverRevivesAnExpiredLicence(t *testing.T) {
	kit, dir := licencetest.New(t, licence.Momo), t.TempDir()
	kit.Hold(t, dir, kit.Licence(noon(), licence.AccountOpen))
	runs, clock := runsOver(t, kit, dir, noon().Add(licence.MaxDays*days))
	refusedWith(t, "day 30", runs.AdmitPlan(planOf(licence.Momo)), licence.ReasonEnded)
	clock.Set(noon().Add(days))
	refusedWith(t, "the clock set back", runs.AdmitPlan(planOf(licence.Momo)), licence.ReasonEnded)
	restarted, _ := runsOver(t, kit, dir, noon().Add(days))
	refusedWith(t, "a restart with the clock set back", restarted.AdmitPlan(planOf(licence.Momo)), licence.ReasonEnded)
}

// @obligation AC-40
// TestAC40TheClockNeverRunsBack reads the latest time seen when the time now is earlier and no real time passed, and
// starts from the time kept in the folder; a folder with no time kept, or none at all, starts from now.
func TestAC40TheClockNeverRunsBack(t *testing.T) {
	dir := t.TempDir()
	clock := &setClock{at: noon()}
	still := (&monoClock{}).Elapsed
	first := licence.NewClockWith(clock.Now, still, dir)
	if got := first.Now(); !got.Equal(noon()) {
		t.Fatalf("the first time is %s", got)
	}
	clock.Set(noon().Add(-time.Hour))
	if got := first.Now(); !got.Equal(noon()) {
		t.Errorf("the clock set back read %s, want %s", got, noon())
	}
	if got := licence.NewClockWith(clock.Now, still, dir).Now(); !got.Equal(noon()) {
		t.Errorf("a restarted clock read %s, want %s", got, noon())
	}
	if got := licence.NewClock(clock.Now, "").Now(); !got.Equal(noon().Add(-time.Hour)) {
		t.Errorf("a clock with no folder read %s", got)
	}
	if err := os.WriteFile(filepath.Join(dir, ".clock"), []byte("not a time"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := licence.NewClock(clock.Now, dir).Now(); !got.Equal(noon().Add(-time.Hour)) {
		t.Errorf("a clock over a broken kept time read %s", got)
	}
	if licence.NewClock(nil, "").Now().IsZero() {
		t.Error("the system clock read zero")
	}
}

// @obligation AC-41
// TestAC41ARunningStoreAgentRunStopsOnceItsLicenceCloses goes on while the licence is open and stops, with the plain
// next step, once a closed licence is held or the licence passes day 30.
func TestAC41ARunningStoreAgentRunStopsOnceItsLicenceCloses(t *testing.T) {
	kit, dir := licencetest.New(t, licence.Momo), t.TempDir()
	kit.Hold(t, dir, kit.Licence(noon(), licence.AccountOpen))
	runs, clock := runsOver(t, kit, dir, noon().Add(time.Hour))
	if reason, stop := runs.StopsRun(licence.Momo); stop || reason != "" {
		t.Fatalf("an open licence stopped the run: %s", reason)
	}
	kit.Hold(t, dir, kit.Licence(noon().Add(time.Minute), licence.AccountClosed))
	if reason, stop := runs.StopsRun(licence.Momo); !stop || reason == "" {
		t.Errorf("a closed licence let the run go on (%q)", reason)
	}
	kit.Hold(t, dir, kit.Licence(noon(), licence.AccountOpen))
	clock.Set(noon().Add(licence.MaxDays * days))
	if _, stop := runs.StopsRun(licence.Momo); !stop {
		t.Error("a licence at day 30 let the run go on")
	}
}

// @obligation AC-42
// TestAC42ACustomersOwnAgentNeverReadsALicence admits and never stops a customer's own agent, even with no licence
// or a closed one held, and never reads the folder for it.
func TestAC42ACustomersOwnAgentNeverReadsALicence(t *testing.T) {
	kit, dir := licencetest.New(t, licence.Momo), t.TempDir()
	kit.Hold(t, dir, kit.Licence(noon(), licence.AccountClosed))
	source := &counting{Source: licence.Folder{Dir: dir}}
	runs := licence.NewRuns(kit.Keys(t), source, licence.ModeGuard, nil)
	if runs.Store(customer) || !runs.Store(licence.Momo) {
		t.Fatal("the store agents are not the ones keys.json lists")
	}
	if err := runs.AdmitPlan(planOf(customer)); err != nil {
		t.Errorf("the customer's own agent was refused: %v", err)
	}
	if reason, stop := runs.StopsRun(customer); stop || reason != "" {
		t.Errorf("the customer's own agent was stopped: %s", reason)
	}
	if source.Reads() != 0 {
		t.Errorf("the customer's own agent read a licence %d times", source.Reads())
	}
	if err := runs.AdmitPlan(planOf(licence.Momo)); err == nil || source.Reads() != 1 {
		t.Errorf("Momo on a closed licence gave %v after %d reads", err, source.Reads())
	}
}

// @obligation AC-40
// TestAC40RunsFromReadsTheSettingsAndAllowsDevOnly builds the run check from a guard's settings: it admits Momo on
// its held licence, refuses with no licence, and lets Momo run without one under baori dev only.
func TestAC40RunsFromReadsTheSettingsAndAllowsDevOnly(t *testing.T) {
	kit, dir := licencetest.New(t, licence.Momo), t.TempDir()
	env := kit.Env(t, dir)
	refusedWith(t, "no licence held", licence.RunsFrom(env, false, nil).AdmitPlan(planOf(licence.Momo)),
		licence.ReasonMissing)
	if err := licence.RunsFrom(env, true, nil).AdmitPlan(planOf(licence.Momo)); err != nil {
		t.Errorf("baori dev refused Momo: %v", err)
	}
	kit.Hold(t, dir, kit.Licence(time.Now().Add(-time.Hour), licence.AccountOpen))
	if err := licence.RunsFrom(env, false, licence.NewClock(nil, dir)).AdmitPlan(planOf(licence.Momo)); err != nil {
		t.Errorf("a held open licence refused Momo: %v", err)
	}
}
