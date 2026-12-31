package location

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/controls/command"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// spoil replaces every kept file of a folder by text that does not read.
func (r *opsRig) spoil(t *testing.T, folder string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(r.dir, folder, "*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("%s holds no file (%v)", folder, err)
	}
	for _, file := range files {
		if err := os.WriteFile(file, []byte("{half"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// A gate whose own records cannot be read or written does nothing, except raise an emergency stop
// for a person: Egret may ask nothing when nobody can read that its access is open.
func TestARecordThatCannotBeKeptStopsEverythingButAStop(t *testing.T) {
	for name, broken := range map[string]func(r *opsRig){
		"no nonce store":        func(r *opsRig) { r.options.Nonces = nil },
		"unwritable nonces":     func(r *opsRig) { r.options.Nonces = &NonceFiles{Dir: unwritable} },
		"no attachments":        func(r *opsRig) { r.options.Attached = nil },
		"no folder":             func(r *opsRig) { r.options.Dir = "" },
		"no audit":              func(r *opsRig) { r.options.Audit = nil },
		"unwritable own folder": func(r *opsRig) { r.options.Dir = unwritable },
	} {
		r := newOpsRig(t)
		broken(r)
		r.start()
		if got := r.send(t, person, r.ask(OpSleepSet)); got.code != chain.CodeStateNotWritable {
			t.Errorf("%s: the sleep answered %d %s", name, got.status, got.raw)
		}
		r.called(t)
	}
	r := newOpsRig(t)
	r.options.Nonces, r.options.Dir = &NonceFiles{Dir: unwritable}, unwritable
	r.start()
	if gap := r.send(t, person, r.ask(OpStopRaise)).good(t).Result.AuditGap; gap == nil || !*gap {
		t.Error("a stop that is on no record does not say so")
	}
	r.called(t, callRaise)
}

func TestARecordThatDoesNotReadIsNeverTakenAsNone(t *testing.T) {
	r := newOpsRig(t)
	same := with("idempotency_key", "wish-of-the-evening")
	r.send(t, egretKey, r.ask(OpSleepSet, same)).good(t)
	r.spoil(t, orderFolder)
	r.send(t, egretKey, r.ask(OpSleepSet)).is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)
	r.spoil(t, outcomeFolder)
	r.send(t, egretKey, r.ask(OpSleepSet, same)).is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)
	r.spoil(t, attachedFolder)
	r.send(t, egretKey, r.ask(OpSleepSet)).is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)
	r.called(t, callPause)
}

// A stop AWS only half did is answered with both halves and kept as no outcome, so the same wish finishes it.
func TestAHalfRaisedStopIsAnsweredAsSuchAndFinishedByTheNextPress(t *testing.T) {
	r := newOpsRig(t)
	r.cloud.half = drivers.StopHalves{Flag: drivers.FlagRaised, Capacity: drivers.HalfFailed}
	same := with("idempotency_key", "wish-of-the-evening")
	halves := r.send(t, egretKey, r.ask(OpStopRaise, same)).good(t).Result.EmergencyStop
	if halves.Capacity != drivers.HalfFailed {
		t.Fatalf("the answer names the halves %+v", halves)
	}
	r.cloud.half = drivers.StopHalves{Flag: drivers.FlagRaised, Capacity: drivers.CapacityLowered, Already: true}
	if got := r.send(t, egretKey, r.ask(OpStopRaise, same)).good(t); got.Outcome != outcomeAlready {
		t.Fatalf("the second press answered %+v", got)
	}
	r.called(t, callRaise, callRaise)
	if lines := r.lines(t); lines[1].Outcome != auditPartly {
		t.Fatalf("the audit ends the half stop as %q", lines[1].Outcome)
	}
}

// A stop whose flag failed holds on its capacity alone. The operation is done, so only the half named in the answer
// says that the flag is not up, and the same wish asks again.
//
// @obligation AC-87
func TestAC87AStopWhoseFlagFailedNamesThatHalfAndTheSameWishAsksAgain(t *testing.T) {
	r := newOpsRig(t)
	r.cloud.half = drivers.StopHalves{Flag: drivers.HalfFailed, Capacity: drivers.CapacityLowered}
	same := with("idempotency_key", "wish-of-the-evening")
	got := r.send(t, egretKey, r.ask(OpStopRaise, same)).good(t)
	if halves := got.Result.EmergencyStop; got.Outcome != outcomeDone || halves.Flag != drivers.HalfFailed ||
		halves.Capacity != drivers.CapacityLowered {
		t.Fatalf("AC-87 the answer is %s with the halves %+v", got.Outcome, halves)
	}
	r.cloud.half = drivers.StopHalves{Flag: drivers.FlagRaised, Capacity: drivers.CapacityLowered}
	if halves := r.send(t, egretKey, r.ask(OpStopRaise, same)).good(t).Result.EmergencyStop; halves.Flag !=
		drivers.FlagRaised {
		t.Fatalf("AC-87 the second press names the halves %+v", halves)
	}
	r.called(t, callRaise, callRaise)
	if lines := r.lines(t); lines[1].Outcome != auditPartly {
		t.Fatalf("AC-87 the audit ends the half stop as %q", lines[1].Outcome)
	}
}

// breaking is a driver that breaks down in the middle of a call.
type breaking struct{ drivers.Driver }

func (b breaking) SetSleep(ctx context.Context, ref drivers.EnvironmentRef, _ string) error {
	return b.Wake(ctx, ref)
}

func TestADriverThatBreaksDownOrHasNoLeverIsADriverFailure(t *testing.T) {
	r := newOpsRig(t)
	r.options.DriverFor = func(context.Context, Place) (drivers.Driver, error) { return breaking{}, nil }
	r.start()
	r.send(t, egretKey, r.ask(OpSleepSet)).is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
	r.send(t, egretKey, r.ask(OpDatabaseWake)).is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
}

func TestAnOldOutcomeIsRemovedFromTheFolder(t *testing.T) {
	records := &gateRecords{dir: t.TempDir()}
	old := time.Now().Add(-25 * time.Hour)
	if err := records.keep("old", outcome{At: old}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(records.dir, outcomeFolder, "old")
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if err := records.keep("new", outcome{At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("an outcome of 25 hours ago is still kept")
	}
	info, err := os.Stat(filepath.Join(records.dir, outcomeFolder, "new"))
	if err != nil || info.Mode() != fs.FileMode(0o600) {
		t.Errorf("the new outcome is kept as %v (%v)", info, err)
	}
}

// One environment asked over and over is slowed down, and its emergency stop is not.
func TestTooManyRequestsForOneEnvironmentNeverHoldBackAStop(t *testing.T) {
	r := newOpsRig(t)
	for range 30 {
		r.send(t, egretKey, r.ask(OpSleepSet)).good(t)
	}
	r.send(t, egretKey, r.ask(OpSleepSet)).is(t, http.StatusTooManyRequests, chain.CodeTooManyUploads)
	r.send(t, egretKey, r.ask(OpStopRaise)).good(t)
}

func TestALongNameIsCutShortInTheAudit(t *testing.T) {
	if got := auditName(strings.Repeat("x", 500)); len(got) != 64 {
		t.Errorf("the audit keeps %d characters of a name", len(got))
	}
}

func TestARequestWithNoOperationOrNoPlaceIsRefused(t *testing.T) {
	r := newOpsRig(t)
	r.send(t, egretKey, map[string]any{"server": server}).is(t, http.StatusBadRequest, chain.CodeBadBundle)
	odd := r.post(t, locations+"EU_MAIN/operations", "", nil)
	odd.is(t, http.StatusConflict, chain.CodeLocationOtherLocation)
	r.options.Server = nil
	r.start()
	r.send(t, egretKey, r.ask(OpSleepSet)).is(t, http.StatusConflict, chain.CodeGateOtherServer)
	c := &asked{location: place, sharing: []Attachment{{Location: ""}, {Location: place}}}
	if got := c.locationsHeld(); got != nil {
		t.Errorf("one location was named as shared: %v", got)
	}
}

func TestAC93WithTheRightMissingTheGateRefusesSleepAloneAndNamesTheRight(t *testing.T) {
	r := newOpsRig(t)
	r.cloud.lacks = "rds:ModifyDBCluster"
	refused := r.send(t, egretKey, r.ask(OpSleepSet))
	refused.is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
	if text := string(refused.raw); !strings.Contains(text, "not granted rds:ModifyDBCluster") ||
		strings.Contains(text, plantedSecret) {
		t.Fatalf("AC-93 the gate answered %s", text)
	}
	r.send(t, egretKey, r.ask(OpDatabaseWake)).good(t)
	r.send(t, egretKey, r.ask(OpStopRaise)).good(t)
	r.called(t, callWake, "raise baori-env-staging")
}

// @obligation AC-101
// TestAC101ThePinsAnswerHoldsDigestsCountsAndTimesAlone reads the pins of a real guard's store seeded with personal
// text, through the gate, and holds the whole answer to its fields.
func TestAC101ThePinsAnswerHoldsDigestsCountsAndTimesAlone(t *testing.T) {
	r := newOpsRig(t)
	r.cloud.pins = plantedPins(t)
	for _, key := range []string{egretKey, person} {
		pinsHoldNoRun(t, r.send(t, key, r.ask(OpPinnedRead)))
	}
	r.cloud.fail = true
	r.send(t, egretKey, r.ask(OpPinnedRead)).is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
}

// plantedPins are the pins of a guard's store whose every run holds personal text.
func plantedPins(t *testing.T) contract.PinnedRuns {
	t.Helper()
	held := memory.New()
	for i, status := range store.Unfinished() {
		run := store.Run{
			ID: "run_planted_" + status, Agent: "planted-agent", Tenant: "planted-tenant", Status: status, Created: now,
			Input: map[string]any{"name": "Ada Planted"}, Result: "planted result", Reason: "planted reason",
			Actor: events.Actor{Kind: "user", Name: "planted-person"},
		}
		if i > 0 {
			run.ReleaseDigest = release(1)
		}
		if err := held.CreateRun(run); err != nil {
			t.Fatal(err)
		}
	}
	var pins contract.PinnedRuns
	raw, err := command.Pins(held)
	if err == nil {
		err = json.Unmarshal(raw, &pins)
	}
	if err != nil {
		t.Fatal(err)
	}
	return pins
}

func pinsHoldNoRun(t *testing.T, answer sent) {
	t.Helper()
	answer.good(t)
	if strings.Contains(strings.ToLower(string(answer.raw)), "planted") {
		t.Fatalf("AC-101 the answer holds run content: %s", answer.raw)
	}
	var got struct {
		Result struct {
			Pins json.RawMessage `json:"pinned_runs"`
		} `json:"result"`
	}
	at := now.UTC().Format(time.RFC3339)
	want := `{"contract_version":"1","more":false,"releases":[{"oldest_started_at":"` + at + `","release_digest":"` +
		release(1) + `","runs":4}],"unrecorded":{"oldest_started_at":"` + at + `","runs":1}}`
	if err := json.Unmarshal(answer.raw, &got); err != nil || string(got.Result.Pins) != want {
		t.Fatalf("AC-101 the pins are %s, want %s", got.Result.Pins, want)
	}
}
