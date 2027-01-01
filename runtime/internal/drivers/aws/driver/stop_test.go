package driver_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/controls/capacity"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	twoTools = `{"id":"first","kind":"tool","tool":"first","access":"read"},` +
		`{"id":"second","kind":"tool","tool":"second","access":"read"}`
	askLead = `{"id":"ask","kind":"approval","approvers":["lead"],"via":{"email":true}}`
)

func operator(*http.Request) controls.Caller { return controls.Caller{Who: "sara", Operator: true} }

// ask calls the console's controls as the operator.
func (r *stopRig) ask(t *testing.T, method, path string) (int, map[string]any) {
	t.Helper()
	recorder := httptest.NewRecorder()
	r.service.Handler(operator).ServeHTTP(recorder, httptest.NewRequestWithContext(
		t.Context(), method, controls.Path+path, http.NoBody))
	return recorder.Code, decoded(t, recorder.Body.Bytes())
}

// blockedRun starts a run that stands in its first tool until let go, and one parked on an approval with its ticket.
func (r *stopRig) blockedRun(t *testing.T) (string, string, func()) {
	t.Helper()
	at, free := make(chan struct{}), make(chan struct{})
	r.stub.On("first", workertest.Script{Execute: func(context.Context, wire.ExecuteRequest) (
		wire.ExecuteResponse, error,
	) {
		close(at)
		<-free
		return wire.ExecuteResponse{Output: map[string]any{}}, nil
	}})
	parked, err := r.start(askLead)
	if err != nil {
		t.Fatal(err)
	}
	r.engine.Wait()
	running, err := r.start(twoTools)
	if err != nil {
		t.Fatal(err)
	}
	<-at
	return running, parked, func() { close(free) }
}

// @obligation AC-86
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC86AStopAskedTwiceRaisesTheFlagFirstHoldsEverythingAndLeavesTheConsole(t *testing.T) {
	r := newStopRig(t, 40)
	running, parked, release := r.blockedRun(t)
	first, second := r.raise(t), r.raise(t)
	if first != (drivers.StopHalves{Flag: "raised", Capacity: "lowered"}) || !second.Already || !second.Whole() {
		t.Fatalf("AC-86 the two presses answered %+v and %+v", first, second)
	}
	if len(r.atFlag) != 1 || r.atFlag[0] != 40 || r.lanes() != 18 || r.stops(t) != 1 {
		t.Fatalf("AC-86 the caps at the flag were %v, then %d, with %d stops", r.atFlag, r.lanes(), r.stops(t))
	}
	if _, err := r.start(twoTools); !errors.Is(err, control.ErrControlled) ||
		!strings.Contains(err.Error(), "Emergency stop is in force on this guard, so this is refused") {
		t.Fatalf("AC-86 a new run was answered %v", err)
	}
	pending, err := r.kept.PendingApprovals()
	if err != nil || len(pending) != 1 {
		t.Fatalf("AC-86 the parked run left %d approvals: %v", len(pending), err)
	}
	ticket := store.Answer{By: "lead", Decision: store.ApprovalApproved, Via: "email", Revision: pending[0].Revision}
	if _, err := r.engine.Answer(pending[0].ID, ticket); err != nil {
		t.Fatalf("AC-86 the arriving ticket was not held but refused: %v", err)
	}
	release()
	r.engine.Wait()
	if a, b := r.status(t, running), r.status(t, parked); a != store.RunHeld || b != store.RunHeld {
		t.Fatalf("AC-86 the running run is %s and the parked run %s", a, b)
	}
	if calls := r.stub.CallsTo(workertest.EndpointExecute, "second"); len(calls) != 0 {
		t.Fatal("AC-86 the running run went past its checkpoint")
	}
	status, read := r.ask(t, http.MethodGet, "")
	state, _ := read["state"].(map[string]any)
	if status != http.StatusOK || read["capacity"] != capacity.Lowered ||
		state["who"] != "sara through the location gate" {
		t.Fatalf("AC-86 the console answered %d %v", status, read)
	}
	if r.lanes() != capacity.ConsoleLanes {
		t.Fatalf("AC-86 with no run running the cap is %d", r.lanes())
	}
}

// @obligation AC-87
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC87AHalfThatFailedIsNamedAndASecondPressFinishesTheJobOnce(t *testing.T) {
	r := newStopRig(t, 40)
	r.kept.down.Store(true)
	got := r.raise(t)
	if got.Flag != drivers.HalfFailed || got.Capacity != drivers.CapacityLowered || r.lanes() != 10 {
		t.Fatalf("AC-87 a failed flag answered %+v with the cap %d", got, r.lanes())
	}
	if r.inForce(t).Action != store.ControlNone {
		t.Fatal("AC-87 a failed flag is in force")
	}
	r.kept.down.Store(false)
	if got := r.raise(t); !got.Whole() || r.stops(t) != 1 || r.inForce(t).Action != store.ControlEmergencyStop {
		t.Fatalf("AC-87 the second press answered %+v with %d stops", got, r.stops(t))
	}
	if got := r.release(t); !got.Whole() || r.lanes() != 40 || r.fake.functions[r.ref.ID].words != "" {
		t.Fatalf("AC-87 the release answered %+v and left the cap %d", got, r.lanes())
	}

	r = newStopRig(t, 40)
	r.refuse(putLanes, 2)
	if got := r.raise(t); got.Flag != drivers.FlagRaised || got.Capacity != drivers.HalfFailed || r.lanes() != 40 {
		t.Fatalf("AC-87 a refused cap answered %+v with the cap %d", got, r.lanes())
	}
	if _, read := r.ask(t, http.MethodGet, ""); read["capacity"] != capacity.NotLowered {
		t.Fatalf("AC-87 the console reads the capacity %v", read["capacity"])
	}
	if got := r.raise(t); !got.Whole() || !got.Already || r.stops(t) != 1 || r.lanes() != 10 {
		t.Fatalf("AC-87 the second press answered %+v with the cap %d", got, r.lanes())
	}
	if r.release(t); r.lanes() != 40 {
		t.Fatalf("AC-87 the release left the cap %d", r.lanes())
	}
}

// @obligation AC-87
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC87AStopWithNeitherHalfIsAnErrorAndTheDriverStandsInForAGuardWithoutTheRight(t *testing.T) {
	r := newStopRig(t, 40)
	r.kept.down.Store(true)
	r.refuse(putLanes, 1)
	if got, err := r.driver.RaiseStop(t.Context(), r.ref, person()); err == nil || got.Flag != drivers.HalfFailed {
		t.Fatalf("AC-87 neither half answered %+v %v", got, err)
	}
	r = newStopRig(t, 40)
	r.refuse(putLanes, 1)
	if got := r.raise(t); !got.Whole() || r.lanes() != 10 {
		t.Fatalf("AC-87 the driver did not lower the cap itself: %+v %d", got, r.lanes())
	}
	if _, read := r.ask(t, http.MethodGet, ""); read["capacity"] != capacity.Lowered {
		t.Fatalf("AC-87 the console reads the capacity %v", read["capacity"])
	}
	r.refuse(putLanes, 1)
	if got := r.release(t); !got.Whole() || r.lanes() != 40 || r.inForce(t).Action != store.ControlNone {
		t.Fatalf("AC-87 the driver did not put the cap back itself: %+v %d", got, r.lanes())
	}
	foreign := drivers.EnvironmentRef{Location: r.ref.Location, ID: foreignID}
	_, raised := r.driver.RaiseStop(t.Context(), foreign, person())
	_, released := r.driver.ReleaseStop(t.Context(), foreign, person())
	if !errors.Is(raised, driver.ErrLocation) || !errors.Is(released, driver.ErrLocation) {
		t.Fatalf("a foreign environment gave %v and %v", raised, released)
	}
}

// @obligation AC-88
func TestAC88TheCapFollowsTheRunningRunsAndComesBackOnRelease(t *testing.T) {
	r := newStopRig(t, 40)
	hold := r.running(t, "run_a", "run_b", "run_c")
	if r.raise(t); r.lanes() != 34 {
		t.Fatalf("AC-88 with 3 running runs the cap is %d", r.lanes())
	}
	if err := r.service.SettleCap(); err != nil || r.lanes() != 34 {
		t.Fatalf("AC-88 the cap went to %d while runs run: %v", r.lanes(), err)
	}
	hold()
	if err := r.service.SettleCap(); err != nil || r.lanes() != 10 {
		t.Fatalf("AC-88 with none running the cap is %d: %v", r.lanes(), err)
	}
	if r.release(t); r.lanes() != 40 {
		t.Fatalf("AC-88 after release the cap is %d", r.lanes())
	}
	for _, earlier := range []int{4, -1} {
		r = newStopRig(t, earlier)
		want := capacity.Target(earlier, 0)
		if r.raise(t); r.lanes() != want {
			t.Errorf("AC-88 from %d the cap is %d, want %d", earlier, r.lanes(), want)
		}
		if r.release(t); r.lanes() != earlier {
			t.Errorf("AC-88 after release the cap is %d, want %d", r.lanes(), earlier)
		}
	}
}

// Egret's key is refused at the gate before the driver is asked, which TestAC75 and TestAC77 of the gate prove; here
// the guard refuses the same event should one reach it.
//
// @obligation AC-89
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC89OnlyAPersonOrTheConsoleReleasesAndTheCapComesBackFirst(t *testing.T) {
	r := newStopRig(t, 40)
	r.raise(t)
	egret := drivers.Asked{Kind: gateevent.SignerEgret, Key: "E-1", At: noon(), Issued: time.Now()}
	if _, err := r.driver.ReleaseStop(t.Context(), r.ref, egret); err == nil {
		t.Fatal("AC-89 Egret released the stop")
	}
	r.refuse(putLanes, 2)
	got := r.release(t)
	if got.Flag != drivers.FlagRaised || got.Capacity != drivers.HalfFailed || got.Whole() ||
		r.inForce(t).Action != store.ControlEmergencyStop {
		t.Fatalf("AC-89 a failed restore answered %+v and left %s", got, r.inForce(t).Action)
	}
	r.atFlag = nil
	if got := r.release(t); !got.Whole() || len(r.atFlag) != 1 || r.atFlag[0] != 40 {
		t.Fatalf("AC-89 the release answered %+v; the cap when the flag was cleared was %v", got, r.atFlag)
	}
	if got := r.release(t); !got.Already {
		t.Fatalf("AC-89 a second release answered %+v", got)
	}

	r.raise(t)
	r.refuse(putLanes, 1)
	status, said := r.ask(t, http.MethodPost, "/undoEmergencyStop")
	_, read := r.ask(t, http.MethodGet, "")
	if status != http.StatusConflict || said["error"] != controls.NotRestored ||
		read["capacity"] != capacity.RestoreFailed || r.inForce(t).Action != store.ControlEmergencyStop {
		t.Fatalf("AC-89 the console's failed release answered %d %v and reads %v", status, said, read["capacity"])
	}
	if status, _ := r.ask(t, http.MethodPost, "/undoEmergencyStop"); status != http.StatusOK || r.lanes() != 40 {
		t.Fatalf("AC-89 the console's release answered %d and left the cap %d", status, r.lanes())
	}
}

// @obligation AC-89
func TestAC89AReleaseWhoseFlagStaysNamesTheFlagAndAFunctionThatFailsIsAnError(t *testing.T) {
	r := newStopRig(t, -1)
	r.raise(t)
	r.refuse(deleteLanes, 1)
	r.fake.invoked = func(payload []byte) (int, any) {
		r.fake.invoked = func([]byte) (int, any) { return http.StatusBadRequest, errorCode("InvalidRequestContentException") }
		return r.function(payload)
	}
	if got := r.release(t); got.Flag != drivers.HalfFailed || got.Capacity != drivers.CapacityRestored {
		t.Fatalf("AC-89 a flag that stayed answered %+v", got)
	}
	if _, err := r.driver.ReleaseStop(t.Context(), r.ref, person()); err == nil {
		t.Fatal("AC-89 a function that failed released the stop")
	}
	r.fake.invoked = func([]byte) (int, any) { return http.StatusOK, map[string]any{} }
	if got := r.raise(t); got.Flag != drivers.HalfFailed {
		t.Fatalf("an answer to nothing was read as %+v", got)
	}
}

// The gate does not know of a stop raised at the console, so the guard refuses a release signed before it, and the
// driver says so and leaves the cap and the flag.
//
// @obligation AC-82
func TestAC82AReleaseSignedBeforeAStopOfTheConsoleIsOldAndMovesNothing(t *testing.T) {
	r := newStopRig(t, 40)
	r.raise(t)
	older := person()
	r.release(t)
	if status, said := r.ask(t, http.MethodPost, "/emergencyStop"); status != http.StatusOK {
		t.Fatalf("the console's stop answered %d %v", status, said)
	}
	older.Issued = older.Issued.Add(-2 * time.Second)
	lanes := r.lanes()
	if _, err := r.driver.ReleaseStop(t.Context(), r.ref, older); !errors.Is(err, drivers.ErrOldRelease) ||
		r.inForce(t).Action != store.ControlEmergencyStop || r.lanes() != lanes {
		t.Fatalf("AC-82 the older release gave %v and left %s with the cap %d", err, r.inForce(t).Action, r.lanes())
	}
	if got := r.release(t); !got.Whole() {
		t.Fatalf("AC-82 a release signed after the stop answered %+v", got)
	}
}
