package licence_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
)

// renewerOver is the renewer and Momo's run check over one folder, on one clock the test sets.
func renewerOver(t *testing.T, kit licencetest.Kit, dir string, now time.Time) (licence.Renewer, *licence.Runs) {
	t.Helper()
	clock := licence.NewClock((&setClock{at: now}).Now, dir)
	return licence.Renewer{Keys: kit.Keys(t), Dir: dir, Clock: clock},
		licence.NewRuns(kit.Keys(t), licence.Folder{Dir: dir}, licence.ModeGuard, clock)
}

func heldIn(t *testing.T, dir string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "momo.json")) //nolint:gosec // the test's own temporary folder
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return raw
}

// @obligation AC-40
// @obligation AC-43
// TestAC40ARenewedLicenceIsTakenExactlyAsSigned writes a verified renewal as Momo's licence file, byte for byte, so
// the run check reads it at once and its end is the end the signed document says, never later.
func TestAC40ARenewedLicenceIsTakenExactlyAsSigned(t *testing.T) {
	kit, dir := licencetest.New(t, licence.Momo), t.TempDir()
	renewer, runs := renewerOver(t, kit, dir, noon().Add(time.Hour))
	refusedWith(t, "before the renewal", runs.AdmitPlan(planOf(licence.Momo)), licence.ReasonMissing)
	doc := kit.Licence(noon(), licence.AccountOpen)
	envelope := kit.Sign(t, doc)
	renewed, err := renewer.Renew(envelope)
	if err != nil || renewed.Agent != licence.Momo || !renewed.Verdict.Run {
		t.Fatalf("the renewal gave %+v (%v)", renewed, err)
	}
	if !bytes.Equal(heldIn(t, dir), envelope) {
		t.Error("the held licence is not the signed envelope")
	}
	if !renewed.Verdict.Ends.Equal(noon().Add(licence.MaxDays * days)) {
		t.Errorf("the renewed licence ends %s, past what it says", renewed.Verdict.Ends)
	}
	if err := runs.AdmitPlan(planOf(licence.Momo)); err != nil {
		t.Errorf("the renewed licence refused Momo: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".new") {
			t.Errorf("a temporary file %s was left", entry.Name())
		}
	}
}

// @obligation AC-40
// @obligation AC-43
// TestAC40ALicenceEgretRelaysButEliyceDidNotSignIsRefused refuses a licence signed by any other key, even though
// Egret sent it, leaves the held licence as it was, and never puts the licence in the error.
func TestAC40ALicenceEgretRelaysButEliyceDidNotSignIsRefused(t *testing.T) {
	kit, egret, dir := licencetest.New(t, licence.Momo), licencetest.New(t, licence.Momo), t.TempDir()
	held := kit.Sign(t, kit.Licence(noon(), licence.AccountOpen))
	if err := os.WriteFile(filepath.Join(dir, "momo.json"), held, 0o600); err != nil {
		t.Fatal(err)
	}
	renewer, runs := renewerOver(t, kit, dir, noon().Add(time.Hour))
	relayed := egret.Sign(t, kit.Licence(noon().Add(time.Minute), licence.AccountOpen))
	for name, envelope := range map[string][]byte{
		"signed by another key": relayed,
		"not an envelope":       []byte(`{"payload":"eyJ9"}`),
		"too large":             make([]byte, 65<<10),
	} {
		_, err := renewer.Renew(envelope)
		if !errors.Is(err, licence.ErrNotTaken) || strings.Contains(err.Error(), "acct_test") {
			t.Errorf("%s: gave %v", name, err)
		}
	}
	if !bytes.Equal(heldIn(t, dir), held) {
		t.Error("a refused renewal changed the held licence")
	}
	if err := runs.AdmitPlan(planOf(licence.Momo)); err != nil {
		t.Errorf("the held licence stopped running: %v", err)
	}
}

// @obligation AC-41
// @obligation AC-43
// TestAC41AClosedLicenceStopsAndANewerOpenOneRunsAtOnce takes a closed renewal, which stops Momo, then a newer open
// one, which admits Momo again at once; an older licence than the one held is refused.
func TestAC41AClosedLicenceStopsAndANewerOpenOneRunsAtOnce(t *testing.T) {
	kit, dir := licencetest.New(t, licence.Momo), t.TempDir()
	renewer, runs := renewerOver(t, kit, dir, noon().Add(3*days))
	steps := []struct {
		issued time.Time
		state  string
		runs   bool
	}{
		{noon(), licence.AccountOpen, true},
		{noon().Add(days), licence.AccountClosed, false},
		{noon().Add(2 * days), licence.AccountOpen, true},
	}
	for _, step := range steps {
		renewed, err := renewer.Renew(kit.Sign(t, kit.Licence(step.issued, step.state)))
		if err != nil || renewed.Verdict.Run != step.runs {
			t.Fatalf("%s at %s gave %+v (%v)", step.state, step.issued, renewed, err)
		}
		_, stops := runs.StopsRun(licence.Momo)
		if admitted := runs.AdmitPlan(planOf(licence.Momo)) == nil; admitted != step.runs || stops == step.runs {
			t.Errorf("%s: admitted %v, stops %v", step.state, admitted, stops)
		}
	}
	newest := heldIn(t, dir)
	for name, doc := range map[string]licenceDoc{
		"an older closed licence": kit.Licence(noon().Add(days), licence.AccountClosed),
		"the same issue again":    kit.Licence(noon().Add(2*days), licence.AccountClosed),
	} {
		if _, err := renewer.Renew(kit.Sign(t, doc)); !errors.Is(err, licence.ErrNotTaken) {
			t.Errorf("%s was taken", name)
		}
	}
	if !bytes.Equal(heldIn(t, dir), newest) {
		t.Error("an older licence replaced the newer one")
	}
}

// @obligation AC-40
// TestAC40ARenewalThatCannotRunOrHasNowhereToGoIsRefused refuses a renewal already past day 30, one issued after
// this guard's clock, one for no store agent, and any renewal when no licence folder is set.
func TestAC40ARenewalThatCannotRunOrHasNowhereToGoIsRefused(t *testing.T) {
	kit, dir := licencetest.New(t, licence.Momo), t.TempDir()
	renewer, _ := renewerOver(t, kit, dir, noon().Add(licence.MaxDays*days))
	for name, envelope := range map[string][]byte{
		"past day 30":       kit.Sign(t, kit.Licence(noon(), licence.AccountOpen)),
		"issued in a month": kit.Sign(t, kit.Licence(noon().Add(2*licence.MaxDays*days), licence.AccountOpen)),
		"for no store agent": func() []byte {
			doc := kit.Licence(noon().Add(days), licence.AccountOpen)
			doc.StoreAgentID = "scout"
			return kit.Sign(t, doc)
		}(),
	} {
		if _, err := renewer.Renew(envelope); !errors.Is(err, licence.ErrNotTaken) {
			t.Errorf("%s was taken", name)
		}
	}
	if heldIn(t, dir) != nil {
		t.Error("a refused renewal was written")
	}
	nowhere := licence.RenewerFrom(func(string) string { return "" }, nil)
	if _, err := nowhere.Renew(kit.Sign(t, kit.Licence(time.Now(), licence.AccountOpen))); !errors.Is(err,
		licence.ErrNotTaken) {
		t.Error("a renewal with no folder was taken")
	}
	fromEnv := licence.RenewerFrom(kit.Env(t, dir), nil)
	if renewed, err := fromEnv.Renew(kit.Sign(t, kit.Licence(time.Now(), licence.AccountOpen))); err != nil ||
		renewed.Agent != licence.Momo {
		t.Errorf("a renewer from the settings gave %+v (%v)", renewed, err)
	}
}
