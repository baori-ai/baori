package location

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

const (
	callRemove = "remove baori-env-staging"
	oldestWait = "2026-12-28T08:15:00Z"
)

// Egret takes staging away and never production, which a present person's key removes. The answer names what stays by
// name, and the gate's record of the environment is gone, so its name can be attached again.
//
// @obligation AC-96
func TestAC96EgretRemovesStagingAndOnlyAPresentPersonProduction(t *testing.T) {
	r := newOpsRig(t)
	files := &AttachedFiles{Dir: r.dir}
	deployed := memo{dir: r.dir, kept: map[string]live{}}
	if err := deployed.put(keyOf(place, staging), live{Release: release(1)}); err != nil {
		t.Fatal(err)
	}
	onProduction := with("environment", Production)
	r.send(t, egretKey, r.ask(OpRunningRemove, onProduction)).is(t, http.StatusForbidden, chain.CodeLocationNeedsPerson)
	r.called(t)
	same := with("idempotency_key", "wish-to-take-staging-away")
	first := r.send(t, egretKey, r.ask(OpRunningRemove, same)).good(t)
	if kept := first.Result.Kept; len(kept) != 1 || kept[0].Name != "baori-env-staging" {
		t.Fatalf("AC-96 the answer keeps %v, want the one plain name", kept)
	}
	if _, attached, err := files.Of(place, staging); attached || err != nil {
		t.Fatalf("AC-96 staging is still attached (%v)", err)
	}
	if was, found := deployed.of(keyOf(place, staging)); found {
		t.Fatalf("AC-96 the gate still takes %s as live in staging", was.Release)
	}
	r.start()
	if again := r.send(t, egretKey, r.ask(OpRunningRemove, same)).good(t); len(again.Result.Kept) != 1 {
		t.Fatalf("AC-96 the same wish asked again answered %+v", again)
	}
	r.send(t, egretKey, r.ask(OpRunningRemove)).is(t, http.StatusConflict, chain.CodeLocationNotAttached)
	r.send(t, person, r.ask(OpRunningRemove, onProduction)).good(t)
	r.called(t, callRemove, "remove baori-env-production")
}

// @obligation AC-95 AC-96
func TestAC95TheGateRefusesARemovalUnderWaitingRunsWithTheirCountAndAge(t *testing.T) {
	r := newOpsRig(t)
	r.cloud.waiting = &drivers.RunsWaitingError{Runs: 3, Oldest: oldestWait}
	got := r.send(t, person, r.ask(OpRunningRemove))
	got.is(t, http.StatusConflict, chain.CodeGateRunsWaiting)
	var refusal struct {
		Runs   int    `json:"waiting_runs"`
		Oldest string `json:"oldest_started_at"`
	}
	if err := json.Unmarshal(got.raw, &refusal); err != nil || refusal.Runs != 3 ||
		refusal.Oldest != oldestWait {
		t.Fatalf("AC-95 the refusal is %s (%v)", got.raw, err)
	}
	checker, err := contract.New(contract.Writer)
	if err == nil {
		err = checker.CheckBytes("gate-upload", "Refusal", got.raw)
	}
	if err != nil {
		t.Fatalf("AC-95 the refusal %s does not fit the contract: %v", got.raw, err)
	}
	if _, attached, _ := (&AttachedFiles{Dir: r.dir}).Of(place, staging); !attached {
		t.Fatal("AC-95 a refused removal dropped the attachment")
	}
}

// A record that cannot be dropped is told, and the next removal finishes the job.
func TestARemovalWhoseRecordStaysIsAskedAgain(t *testing.T) {
	r := newOpsRig(t)
	stuck := filepath.Join(r.dir, deployedFolder, keyOf(place, staging), "held")
	if err := os.MkdirAll(stuck, 0o700); err != nil {
		t.Fatal(err)
	}
	r.send(t, egretKey, r.ask(OpRunningRemove)).is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)
	if err := os.RemoveAll(filepath.Dir(stuck)); err != nil {
		t.Fatal(err)
	}
	r.cloud.unnamed = errors.New(plantedSecret)
	r.send(t, egretKey, r.ask(OpRunningRemove)).is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
	r.cloud.unnamed = nil
	r.send(t, egretKey, r.ask(OpRunningRemove)).good(t)
	r.called(t, callRemove, callRemove, callRemove)
}

// unmark makes the record of an environment what a gate kept before it noted whether the environment is production.
func unmark(t *testing.T, files *AttachedFiles, environment string) {
	t.Helper()
	was := map[string]any{}
	raw, err := os.ReadFile(files.path(place, environment))
	if err == nil {
		err = json.Unmarshal(raw, &was)
	}
	delete(was, "production")
	if raw, _ = json.Marshal(was); err == nil {
		err = os.WriteFile(files.path(place, environment), raw, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// markOf is the mark an environment's record holds.
func markOf(t *testing.T, files *AttachedFiles, environment string) string {
	t.Helper()
	was, _, err := files.Of(place, environment)
	if err != nil {
		t.Fatal(err)
	}
	if was.Production == nil {
		return "unknown"
	}
	return strconv.FormatBool(*was.Production)
}

// An environment attached before the gate noted production may be production whatever its name, so Egret never removes
// it and a key without a present person changes nothing there. A present person still may.
//
// @obligation AC-96
func TestAC96AnEnvironmentNobodySaidIsATestOneIsTakenForProduction(t *testing.T) {
	r := newOpsRig(t)
	unmark(t, &AttachedFiles{Dir: r.dir}, staging)
	r.send(t, egretKey, r.ask(OpRunningRemove)).is(t, http.StatusForbidden, chain.CodeLocationNeedsPerson)
	r.send(t, strictBot, r.ask(OpSleepSet)).is(t, http.StatusForbidden, chain.CodeLocationNeedsPerson)
	r.called(t)
	r.send(t, person, r.ask(OpRunningRemove)).good(t)
	r.called(t, callRemove)
}

// A new attach may call an environment production and never takes that word back without a present person. One nobody
// said anything of is attached again and stays unknown until a present person says it is a test environment.
//
// @obligation AC-96
func TestAC96OnlyAPresentPersonSaysAnEnvironmentIsNoLongerProduction(t *testing.T) {
	r := newDeployRig(t, nil)
	r.base.DriverFor = nil
	mux := http.NewServeMux()
	mux.Handle(chain.LocationEnvironmentPattern, NewAttachHandler(r.base))
	gate := rig{mux: mux, driver: r.driver, audit: r.audit, dir: r.dir}
	attach := func(key, environment string, production bool, n int) sent {
		doc := only(request(nonce(n)), environment)
		doc["environments"].([]any)[0].(map[string]any)[Production] = production
		return gate.send(t, attachPath+environment, r.w.bundle(t, key, doc))
	}
	unmark(t, r.attached, staging)
	attach(strictBot, staging, false, 1).is(t, http.StatusCreated, "")
	if got := markOf(t, r.attached, staging); got != "unknown" {
		t.Fatalf("AC-96 a key with no present person made the mark %s", got)
	}
	attach(person, staging, false, 2).is(t, http.StatusCreated, "")
	if got := markOf(t, r.attached, staging); got != "false" {
		t.Fatalf("AC-96 a present person's attach left the mark %s", got)
	}
	attach(person, qa, true, 3).is(t, http.StatusCreated, "")
	before := r.driver.calls()
	attach(strictBot, qa, false, 4).is(t, http.StatusForbidden, chain.CodeLocationNeedsPerson)
	if got := markOf(t, r.attached, qa); got != "true" || r.driver.calls() != before {
		t.Fatalf("AC-96 the refused attach left the mark %s and made %d calls", got, r.driver.calls()-before)
	}
	attach(person, qa, false, 5).is(t, http.StatusCreated, "")
	if got := markOf(t, r.attached, qa); got != "false" {
		t.Fatalf("AC-96 the present person's word left the mark %s", got)
	}
}
