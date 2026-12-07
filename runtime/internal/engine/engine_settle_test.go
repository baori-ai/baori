package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

const (
	oldSettings = "old settings"
	newSettings = "new settings"
)

// settledTitle lays the title it holds over a copy of each plan, as the applied settings overlay does.
type settledTitle struct {
	title atomic.Pointer[string]
	asked atomic.Int32
}

func (s *settledTitle) settle(p *plan.Plan) (*plan.Plan, error) {
	s.asked.Add(1)
	copied := *p
	copied.Title = *s.title.Load()
	return &copied, nil
}

func (s *settledTitle) set(title string) { s.title.Store(&title) }

// snapshotTitle is the title of the plan a run recorded when it started.
func snapshotTitle(b *bench, runID string) string {
	b.t.Helper()
	run, _, err := b.store.LoadRun(runID)
	if err != nil {
		b.t.Fatalf("loading the run: %v", err)
	}
	var p plan.Plan
	if err := json.Unmarshal(run.Plan, &p); err != nil {
		b.t.Fatalf("decoding the run's plan: %v", err)
	}
	return p.Title
}

func seamEngine(b *bench, settle func(*plan.Plan) (*plan.Plan, error), admit func(*plan.Plan) error) *engine.Engine {
	b.t.Helper()
	o := engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
		Settle: settle,
	}
	if admit != nil {
		o.AdmitPlan = func(p *plan.Plan) (any, error) { return nil, admit(p) }
	}
	e := engine.New(o)
	b.t.Cleanup(e.Close)
	return e
}

// held makes the tool name tell entered when it is called and answer only once release is closed.
func held(b *bench, name string) (entered, release chan struct{}) {
	entered, release = make(chan struct{}), make(chan struct{})
	b.stub.On(name, script(func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		close(entered)
		<-release
		return wire.ExecuteResponse{Output: map[string]any{}}, nil
	}))
	return entered, release
}

// @obligation AC-03
// TestAC03SettleRunsBeforeTheSnapshotAndARunningRunKeepsItsSettings proves Settle gives the plan a new run records
// and runs on, and a run already going keeps the settings it started with when new ones apply.
func TestAC03SettleRunsBeforeTheSnapshotAndARunningRunKeepsItsSettings(t *testing.T) {
	inBubble(t, func(b *bench) {
		settings := &settledTitle{}
		settings.set(oldSettings)
		e := seamEngine(b, settings.settle, nil)
		entered, release := held(b, "first")
		var calls atomic.Int32
		counted(b, "second", &calls, nil)
		given := planOf(b.t, firstTool, secondTool)
		running, err := e.Start(engine.StartRequest{Plan: given})
		if err != nil {
			t.Fatal(err)
		}
		<-entered
		settings.set(newSettings)
		fresh, err := e.Start(engine.StartRequest{Plan: planOf(b.t, secondTool)})
		if err != nil {
			t.Fatal(err)
		}
		close(release)
		e.Wait()
		if given.Title != "" {
			t.Errorf("Settle changed the plan it was given: %q", given.Title)
		}
		if old, fresh := snapshotTitle(b, running), snapshotTitle(b, fresh); old != oldSettings || fresh != newSettings {
			t.Errorf("the running run's plan has title %q and the new run's %q", old, fresh)
		}
		if b.status(running) != store.RunCompleted || b.status(fresh) != store.RunCompleted || calls.Load() != 2 {
			t.Errorf("the runs ended %s and %s after %d calls", b.status(running), b.status(fresh), calls.Load())
		}
		if settings.asked.Load() != 2 {
			t.Errorf("Settle was asked %d times, want 2", settings.asked.Load())
		}
	})
}

// @obligation AC-03
// TestAC03ASettleErrorRefusesTheRun proves an error from Settle refuses the run before anything is recorded.
func TestAC03ASettleErrorRefusesTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		broken := errors.New("the applied settings could not be read")
		e := seamEngine(b, func(*plan.Plan) (*plan.Plan, error) { return nil, broken }, nil)
		var calls atomic.Int32
		counted(b, "first", &calls, nil)
		if _, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)}); !errors.Is(err, broken) {
			t.Fatalf("got %v, want the settle error", err)
		}
		e.Wait()
		if calls.Load() != 0 {
			t.Errorf("a refused run called %d tools", calls.Load())
		}
	})
}

// @obligation AC-03
// TestAC03AdmitPlanSeesTheSettledPlanAndItsErrorRefusesTheStart proves AdmitPlan is asked with the plan Settle gave,
// and its error refuses the start with no tool called, while an admitted run runs.
func TestAC03AdmitPlanSeesTheSettledPlanAndItsErrorRefusesTheStart(t *testing.T) {
	inBubble(t, func(b *bench) {
		settings := &settledTitle{}
		settings.set("store agent")
		closed := errors.New("this store agent's licence is closed")
		var seen atomic.Pointer[plan.Plan]
		refuse := true
		e := seamEngine(b, settings.settle, func(p *plan.Plan) error {
			seen.Store(p)
			if refuse {
				return closed
			}
			return nil
		})
		var calls atomic.Int32
		counted(b, "first", &calls, nil)
		if _, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)}); !errors.Is(err, closed) {
			t.Fatalf("got %v, want the AdmitPlan refusal", err)
		}
		e.Wait()
		if saw := seen.Load(); calls.Load() != 0 || saw == nil || saw.Title != "store agent" {
			t.Fatalf("a refused start called %d tools; AdmitPlan saw %v", calls.Load(), saw)
		}
		refuse = false
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		if calls.Load() != 1 || b.status(runID) != store.RunCompleted {
			t.Errorf("an admitted run ended %s after %d calls", b.status(runID), calls.Load())
		}
	})
}

// @obligation AC-03
// TestAC03UnsetSeamsChangeNothing proves an engine with Settle and AdmitPlan unset records the plan it is given.
func TestAC03UnsetSeamsChangeNothing(t *testing.T) {
	inBubble(t, func(b *bench) {
		e := seamEngine(b, nil, nil)
		var calls atomic.Int32
		counted(b, "first", &calls, nil)
		given := planOf(b.t, firstTool)
		given.Title = "as given"
		runID, err := e.Start(engine.StartRequest{Plan: given})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		if snapshotTitle(b, runID) != "as given" || calls.Load() != 1 || b.status(runID) != store.RunCompleted {
			t.Errorf("an unset seam run ended %s with %d calls", b.status(runID), calls.Load())
		}
	})
}
