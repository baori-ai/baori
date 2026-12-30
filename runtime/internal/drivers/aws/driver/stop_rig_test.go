package driver_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/folderwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/pinwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/stopwire"
	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/controls/command"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	putLanes    = "PUT 2017-10-31 functions concurrency"
	deleteLanes = "DELETE 2017-10-31 functions concurrency"
	refused     = http.StatusForbidden
)

var errFlag = errors.New("the run database is down")

// flagStore is the run database of the environment, whose control state can refuse a write.
type flagStore struct {
	store.Store
	down atomic.Bool
	// lanesAtFlag reads the cap when the flag is written.
	lanesAtFlag func()
}

func (f *flagStore) SetControl(state store.ControlState, record store.ControlRecord) (store.ControlState, error) {
	if f.down.Load() {
		return store.ControlState{}, errFlag
	}
	f.lanesAtFlag()
	return f.Store.SetControl(state, record)
}

// stopRig is one deployed environment whose function answers control events with a real guard's controls on a real
// run database, moving its own cap on the same fake AWS.
type stopRig struct {
	fake    *fakeAWS
	driver  drivers.Stopper
	harness *harness
	ref     drivers.EnvironmentRef
	kept    *flagStore
	service *controls.Service
	engine  *engine.Engine
	stub    *workertest.Stub
	// atFlag are the caps read each time the flag was written.
	atFlag []int
}

func newStopRig(t *testing.T, earlier int) *stopRig {
	t.Helper()
	fake, h, ref := deployed(t)
	opened, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "run", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	r := &stopRig{
		fake: fake, driver: h.driver, harness: h, ref: ref, stub: workertest.New(), kept: &flagStore{Store: opened},
	}
	r.kept.lanesAtFlag = func() { r.atFlag = append(r.atFlag, r.lanes()) }
	if earlier >= 0 {
		fake.functions[ref.ID].lanes = &earlier
	}
	if r.service, err = controls.New(r.kept, scheduler.SystemClock{}); err != nil {
		t.Fatal(err)
	}
	settings := map[string]string{
		"AWS_LAMBDA_FUNCTION_NAME": ref.ID, "BAORI_DRIVERS_AWS_ENDPOINT": fake.url, regionKey: region,
		"AWS_ACCESS_KEY_ID": "AKIAGUARD", "AWS_SECRET_ACCESS_KEY": "guard-secret",
	}
	stopwire.Cap(r.service, any(opened).(stopwire.Parts), stopwire.Function{
		Env: func(key string) string { return settings[key] }, RegionKey: regionKey, Clock: scheduler.SystemClock{},
	}, r.kept)
	r.engine = engine.New(engine.Options{
		Store: r.kept, Worker: r.stub, Hub: events.NewHub(), Logger: slog.New(slog.DiscardHandler), Controls: r.service,
	})
	t.Cleanup(r.engine.Close)
	r.service.Effect(r.engine.Effects())
	fake.invoked = r.function
	return r
}

// function is the environment's function: it does what the control event says, or fails as the bootstrap does.
func (r *stopRig) function(payload []byte) (int, any) {
	event, err := gateevent.Read(payload)
	if err != nil {
		return http.StatusBadRequest, errorCode("InvalidRequestContentException")
	}
	kept, _ := r.kept.Store.(pinwire.Store)
	answer, err := command.Event(r.service, r.kept, event)
	switch event.Control {
	case gateevent.SetFolders:
		answer, err = folderwire.Set(context.Background(), kept, "", event)
	case gateevent.ChoosePins:
		answer, err = pinwire.Choose(context.Background(), kept, r.engine, event)
	case gateevent.ReadPins:
		answer, err = pinwire.Mark(context.Background(), kept, answer)
	}
	if err != nil {
		return http.StatusBadRequest, errorCode("InvalidRequestContentException")
	}
	return http.StatusOK, answer
}

func (r *stopRig) lanes() int {
	r.fake.mu.Lock()
	defer r.fake.mu.Unlock()
	if held := r.fake.functions[r.ref.ID].lanes; held != nil {
		return *held
	}
	return -1
}

func (r *stopRig) refuse(operation string, times int) {
	r.fake.mu.Lock()
	defer r.fake.mu.Unlock()
	r.fake.answers[operation] = slices.Repeat([]int{refused}, times)
}

func person() drivers.Asked {
	return drivers.Asked{Kind: "person", Key: "K-1", Person: "sara", At: noon()}
}

func (r *stopRig) raise(t *testing.T) drivers.StopHalves {
	t.Helper()
	halves, err := r.driver.RaiseStop(t.Context(), r.ref, person())
	if err != nil {
		t.Fatalf("raising the stop: %v", err)
	}
	return halves
}

func (r *stopRig) release(t *testing.T) drivers.StopHalves {
	t.Helper()
	halves, err := r.driver.ReleaseStop(t.Context(), r.ref, person())
	if err != nil {
		t.Fatalf("releasing the stop: %v", err)
	}
	return halves
}

func (r *stopRig) inForce(t *testing.T) store.ControlState {
	t.Helper()
	held, err := r.service.State()
	if err != nil {
		t.Fatal(err)
	}
	return held
}

// stops counts the emergency stops the record holds.
func (r *stopRig) stops(t *testing.T) int {
	t.Helper()
	records, err := r.kept.ControlRecords(50)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, record := range records {
		if record.Action == store.ControlEmergencyStop && record.Outcome == store.ControlApplied {
			count++
		}
	}
	return count
}

func (r *stopRig) start(steps string) (string, error) {
	made, err := plan.Decode(strings.NewReader(
		`{"plan":1,"agent":"demo","version":"1.0.0","input":{},"steps":[` + steps + `]}`))
	if err != nil {
		return "", err
	}
	return r.engine.Start(engine.StartRequest{Plan: made})
}

func (r *stopRig) status(t *testing.T, id string) string {
	t.Helper()
	run, _, err := r.kept.LoadRun(id)
	if err != nil {
		t.Fatal(err)
	}
	return run.Status
}

// running stores runs that are running, and gives how to hold them all at their checkpoints.
func (r *stopRig) running(t *testing.T, ids ...string) func() {
	t.Helper()
	for _, id := range ids {
		if err := r.kept.CreateRun(store.Run{ID: id, Status: store.RunRunning, Created: noon()}); err != nil {
			t.Fatal(err)
		}
	}
	return func() {
		for _, id := range ids {
			run, _, err := r.kept.LoadRun(id)
			run.Status = store.RunHeld
			if err = errors.Join(err, r.kept.UpdateRun(run)); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func decoded(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
