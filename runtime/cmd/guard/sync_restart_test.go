package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	knowledgewire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
)

const (
	syncSet      = "policies"
	policyFolder = "knowledge/policies"
	syncPlan     = `{"plan":1,"agent":"helpdesk","version":"1.0.0","input":{"type":"object","properties":` +
		`{"body":{"type":"string","untrusted":true}}},"knowledge":["policies:read"],"steps":[{"id":"policies",` +
		`"kind":"knowledge","set":"policies","verb":"search","forReads":["input.body"],"dataClass":"internal",` +
		`"sources":[{"kind":"folder","location":"knowledge/policies"}]}]}`
)

// How many documents a set has, and at which of them the guard dies: past the first checkpoint. The large set is the
// one of the forced restart. The syncs a guard leaves to another have a smaller one, as it gives them the same
// checkpoint in less time.
const (
	largeDocs, largeDieAt = 1200, 700
	leftDocs, leftDieAt   = 560, 520
)

var errGuardDied = errors.New("the guard process died")

// diesAt is the guard's knowledge store until the guard dies at one document write: from then on its run store and
// checkpoint book keep nothing, as a killed process writes nothing more.
type diesAt struct {
	knowledgewire.Driver
	mu   sync.Mutex
	n    int
	at   int
	dead *atomic.Bool
}

func (d *diesAt) StoreDocument(ctx context.Context, tenant string, doc knowledgewire.Document) (int, int, error) {
	d.mu.Lock()
	d.n++
	if d.n == d.at {
		d.dead.Store(true)
	}
	d.mu.Unlock()
	if d.dead.Load() {
		return 0, 0, errGuardDied
	}
	return d.Driver.StoreDocument(ctx, tenant, doc)
}

type deadRuns struct {
	store.Store
	dead *atomic.Bool
}

func (d deadRuns) SaveStep(runID, path string, res store.StepResult) error {
	if d.dead.Load() {
		return errGuardDied
	}
	return d.Store.SaveStep(runID, path, res)
}

func (d deadRuns) UpdateRun(run store.Run) error {
	if d.dead.Load() {
		return errGuardDied
	}
	return d.Store.UpdateRun(run)
}

type deadBook struct {
	checkpoints.Book
	dead *atomic.Bool
}

func (d deadBook) Save(ctx context.Context, cp checkpoints.Checkpoint, items []checkpoints.Item) error {
	if d.dead.Load() {
		return errGuardDied
	}
	return d.Book.Save(ctx, cp, items)
}

// syncDyingGuard starts the guard and syncs the large folder on its own store and checkpoint book until the guard
// dies part way, then closes the guard under the sync, and gives the sync's run id. The sync reads the guard's fake
// clock, so it checkpoints at the batch cap and never on the machine's wall time.
func syncDyingGuard(t *testing.T, g *wakeGuard, dieAt int) string {
	t.Helper()
	return syncDyingOn(t, g, dieAt, nil)
}

// syncDyingOn is syncDyingGuard on a knowledge store of the test's own, or on the guard's durable one when it gives
// none.
func syncDyingOn(t *testing.T, g *wakeGuard, dieAt int, driver knowledgewire.Driver) string {
	t.Helper()
	s := g.serving()
	opened, e, _, err := start(context.Background(), &s)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	set := &plan.Step{}
	if err := json.Unmarshal([]byte(syncPlan), &struct {
		Steps []*plan.Step `json:"steps"`
	}{Steps: []*plan.Step{set}}); err != nil {
		t.Fatal(err)
	}
	if driver == nil {
		driver = opened.knowledge
	}
	dead := &atomic.Bool{}
	service := &syncs.Service{
		Driver: &diesAt{Driver: driver, at: dieAt, dead: dead}, Folders: os.DirFS("."),
		Runs: deadRuns{Store: opened.Store, dead: dead}, Book: deadBook{Book: opened.loops, dead: dead},
		Now:   g.clock.Now,
		Sets:  func(name string) (*plan.Step, bool) { return set, name == syncSet },
		Audit: slog.New(slog.DiscardHandler),
	}
	planned, err := service.Plan(t.Context(), syncSet)
	if err != nil {
		t.Fatal(err)
	}
	applied, err := service.Apply(t.Context(), syncSet, planned.Token, false)
	if !errors.Is(err, errGuardDied) {
		t.Fatalf("the sync on the dying guard gave %v", err)
	}
	e.Close()
	_ = opened.Close()
	return applied.Run
}

func TestAC6Acceptance20ALargeSyncIsAForEachRunWithCheckpointsThatSurvivesAForcedRestart(t *testing.T) {
	g := newWakeGuard(t, map[string]string{"helpdesk": syncPlan}, `[]`)
	g.options.Mode = engine.ModeLive
	for i := range largeDocs {
		writeFile(t, fmt.Sprintf("knowledge/policies/part%d/doc%04d.md", i%4, i),
			fmt.Sprintf("# Policy %d\n\n## Rule\n\nRule %d holds.\n", i, i))
	}
	runID := syncDyingGuard(t, g, largeDieAt)
	again := restartedGuard(t, g)
	run, steps, err := again.LoadRun(runID)
	if err != nil || run.Status != store.RunCompleted || run.Agent != syncs.AgentOf(syncSet) || len(steps) != 1 {
		t.Fatalf("after the restart the sync run is %+v with %d steps (%v)", run, len(steps), err)
	}
	var drawn plan.Plan
	if err := json.Unmarshal(run.Plan, &drawn); err != nil || drawn.Steps[0].Kind != plan.KindEach {
		t.Fatalf("the living view draws the sync run's plan %s", run.Plan)
	}
	keptEveryDocument(t, again, run, largeDocs)
}

// keptEveryDocument checks the restarted sync finished its last checkpoint and the store keeps every document.
func keptEveryDocument(t *testing.T, again kept, run store.Run, docs int) {
	t.Helper()
	cp, ok, err := again.loops.Checkpoint(t.Context(), run.ID, syncs.DocumentsStep)
	if err != nil || !ok || cp.Status != checkpoints.Finished || cp.Count != docs+1 {
		t.Fatalf("the last checkpoint is %+v (%v), want finished with every document and the end counted once", cp, err)
	}
	scope := knowledgewire.Scope{Tenant: knowledge.Tenant, Set: syncSet}
	refs, err := again.knowledge.ListDocuments(t.Context(), scope)
	if err != nil || len(refs) != docs {
		t.Fatalf("after the restart the store keeps %d documents (%v), want %d; run %+v",
			len(refs), err, docs, run.Result)
	}
}
