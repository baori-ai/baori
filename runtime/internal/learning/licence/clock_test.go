package licence_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
)

// keptIn reads the time the licence clock kept in the folder.
func keptIn(t *testing.T, dir string) time.Time {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, ".clock")) //nolint:gosec // the test's own temporary folder
	if err != nil {
		t.Fatal(err)
	}
	at, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// @obligation AC-40
// TestAC40AWrongFutureTimeMovesTheKeptTimeADayPastTheLongestLicenceAtMost reads a wrong time ten years on once: the
// kept time moves on by 31 days at most, so a restart does not keep the wrong time, and a licence held before it
// still reads as ended.
func TestAC40AWrongFutureTimeMovesTheKeptTimeADayPastTheLongestLicenceAtMost(t *testing.T) {
	kit, dir := licencetest.New(t, licence.Momo), t.TempDir()
	kit.Hold(t, dir, kit.Licence(noon(), licence.AccountOpen))
	runs, clock := runsOver(t, kit, dir, noon())
	if err := runs.AdmitPlan(planOf(licence.Momo)); err != nil {
		t.Fatalf("at issue: refused %v", err)
	}
	clock.Set(noon().AddDate(10, 0, 0))
	refusedWith(t, "ten years on", runs.AdmitPlan(planOf(licence.Momo)), licence.ReasonEnded)
	if got, want := keptIn(t, dir), noon().Add((licence.MaxDays+1)*days); !got.Equal(want) {
		t.Errorf("the kept time is %s, want %s", got, want)
	}
	restarted, _ := runsOver(t, kit, dir, noon().Add(time.Hour))
	refusedWith(t, "a restart after the wrong time", restarted.AdmitPlan(planOf(licence.Momo)), licence.ReasonEnded)
}

// @obligation AC-40
// TestAC40ANewerSignedLicenceBringsBackAClockSetByAWrongFutureTime reads a wrong time ten years on, then takes a
// newer licence Egret signed: the clock comes back to the system time, keeps it across a restart, and the licence runs.
func TestAC40ANewerSignedLicenceBringsBackAClockSetByAWrongFutureTime(t *testing.T) {
	kit, dir := licencetest.New(t, licence.Momo), t.TempDir()
	system := &setClock{at: noon()}
	clock := licence.NewClock(system.Now, dir)
	renewer := licence.Renewer{Keys: kit.Keys(t), Dir: dir, Clock: clock}
	runs := licence.NewRuns(kit.Keys(t), licence.Folder{Dir: dir}, licence.ModeGuard, clock)
	clock.Now()
	system.Set(noon().AddDate(10, 0, 0))
	clock.Now()
	system.Set(noon().Add(2 * days))
	renewed, err := renewer.Renew(kit.Sign(t, kit.Licence(noon().Add(2*days), licence.AccountOpen)))
	if err != nil || !renewed.Verdict.Run {
		t.Fatalf("the newer licence gave %+v (%v)", renewed, err)
	}
	if err := runs.AdmitPlan(planOf(licence.Momo)); err != nil {
		t.Errorf("the newer licence refused Momo: %v", err)
	}
	if got := keptIn(t, dir); !got.Equal(noon().Add(2 * days)) {
		t.Errorf("the kept time is %s after the newer licence", got)
	}
	if got := licence.NewClock(system.Now, dir).Now(); !got.Equal(noon().Add(2 * days)) {
		t.Errorf("a restarted clock read %s", got)
	}
}

// @obligation AC-40
// TestAC40AClockSetBackIsNotBroughtBackWithoutANewerSignedLicence sets the clock back past an ended licence: the same
// licence again, or an older one, does not bring the clock back, and a newer one issued near the clock's time does
// not move it either.
func TestAC40AClockSetBackIsNotBroughtBackWithoutANewerSignedLicence(t *testing.T) {
	kit, dir := licencetest.New(t, licence.Momo), t.TempDir()
	system := &setClock{at: noon()}
	clock := licence.NewClock(system.Now, dir)
	renewer := licence.Renewer{Keys: kit.Keys(t), Dir: dir, Clock: clock}
	runs := licence.NewRuns(kit.Keys(t), licence.Folder{Dir: dir}, licence.ModeGuard, clock)
	if _, err := renewer.Renew(kit.Sign(t, kit.Licence(noon(), licence.AccountOpen))); err != nil {
		t.Fatal(err)
	}
	ended := noon().Add(licence.MaxDays * days)
	system.Set(ended)
	refusedWith(t, "day 30", runs.AdmitPlan(planOf(licence.Momo)), licence.ReasonEnded)
	system.Set(noon().Add(days))
	for name, issued := range map[string]time.Time{"the same licence": noon(), "an older one": noon().Add(-days)} {
		if _, err := renewer.Renew(kit.Sign(t, kit.Licence(issued, licence.AccountOpen))); err == nil {
			t.Errorf("%s was taken", name)
		}
		refusedWith(t, name+" with the clock set back", runs.AdmitPlan(planOf(licence.Momo)), licence.ReasonEnded)
	}
	clock.Vouch(ended.Add(-time.Minute))
	if got := clock.Now(); !got.Equal(ended) {
		t.Errorf("a licence issued near the clock's time moved it to %s", got)
	}
}
