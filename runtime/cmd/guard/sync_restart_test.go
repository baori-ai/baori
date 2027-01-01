package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	knowledgewire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
)

const (
	syncDocs     = 1200
	syncDieAt    = 700
	syncSet      = "policies"
	policyFolder = "knowledge/policies"
	syncPlan     = `{"plan":1,"agent":"helpdesk","version":"1.0.0","input":{"type":"object","properties":` +
		`{"body":{"type":"string","untrusted":true}}},"knowledge":["policies:read"],"steps":[{"id":"policies",` +
		`"kind":"knowledge","set":"policies","verb":"search","forReads":["input.body"],"dataClass":"internal",` +
		`"sources":[{"kind":"folder","location":"knowledge/policies"}]}]}`
)

var errGuardDied = errors.New("the guard process died")

// diesAt is the guard's knowledge store until the guard dies at one document write: from then on its run store and
// checkpoint book keep nothing, as a killed process writes nothing more.
type diesAt struct {
	knowledgewire.Driver
	mu   sync.Mutex
	n    int
	dead *atomic.Bool
}

func (d *diesAt) StoreDocument(ctx context.Context, tenant string, doc knowledgewire.Document) (int, int, error) {
	d.mu.Lock()
	d.n++
	if d.n == syncDieAt {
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
func syncDyingGuard(t *testing.T, g *wakeGuard) string {
	t.Helper()
	return syncDyingOn(t, g, nil)
}

// syncDyingOn is syncDyingGuard on a knowledge store of the test's own, or on the guard's durable one when it gives
// none.
func syncDyingOn(t *testing.T, g *wakeGuard, driver knowledgewire.Driver) string {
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
		Driver: &diesAt{Driver: driver, dead: dead}, Folders: os.DirFS("."),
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
	for i := range syncDocs {
		writeFile(t, fmt.Sprintf("knowledge/policies/part%d/doc%04d.md", i%4, i),
			fmt.Sprintf("# Policy %d\n\n## Rule\n\nRule %d holds.\n", i, i))
	}
	runID := syncDyingGuard(t, g)
	again := restartedGuard(t, g)
	run, steps, err := again.LoadRun(runID)
	if err != nil || run.Status != store.RunCompleted || run.Agent != syncs.AgentOf(syncSet) || len(steps) != 1 {
		t.Fatalf("after the restart the sync run is %+v with %d steps (%v)", run, len(steps), err)
	}
	var drawn plan.Plan
	if err := json.Unmarshal(run.Plan, &drawn); err != nil || drawn.Steps[0].Kind != plan.KindEach {
		t.Fatalf("the living view draws the sync run's plan %s", run.Plan)
	}
	keptEveryDocument(t, again, run)
}

// keptEveryDocument checks the restarted sync finished its last checkpoint and the store keeps every document.
func keptEveryDocument(t *testing.T, again kept, run store.Run) {
	t.Helper()
	cp, ok, err := again.loops.Checkpoint(t.Context(), run.ID, syncs.DocumentsStep)
	if err != nil || !ok || cp.Status != checkpoints.Finished || cp.Count != syncDocs+1 {
		t.Fatalf("the last checkpoint is %+v (%v), want finished with every document and the end counted once", cp, err)
	}
	scope := knowledgewire.Scope{Tenant: knowledge.Tenant, Set: syncSet}
	refs, err := again.knowledge.ListDocuments(t.Context(), scope)
	if err != nil || len(refs) != syncDocs {
		t.Fatalf("after the restart the store keeps %d documents (%v), want %d; run %+v",
			len(refs), err, syncDocs, run.Result)
	}
}

// lasting is a store in memory that says it outlives the guard, as an older guard on fakes took its own to be.
type lasting struct{ knowledgewire.Driver }

func (l lasting) Declare() knowledgewire.Declaration {
	declared := l.Driver.Declare()
	declared.Durable = true
	return declared
}

// leftGuard is a guard whose folder holds the large set.
func leftGuard(t *testing.T, mode string) *wakeGuard {
	t.Helper()
	g := newWakeGuard(t, map[string]string{"helpdesk": syncPlan}, `[]`)
	g.options.Mode = mode
	for i := range syncDocs {
		writeFile(t, fmt.Sprintf("knowledge/policies/part%d/doc%04d.md", i%4, i),
			fmt.Sprintf("# Policy %d\n\n## Rule\n\nRule %d holds.\n", i, i))
	}
	return g
}

// inMode starts the guard again in a mode, as serve does, waits for what it resumes, and gives its store and its API.
// It stands until the next start in this test, or until the test ends.
func inMode(t *testing.T, g *wakeGuard, mode string) (kept, http.Handler) {
	t.Helper()
	if g.stop != nil {
		g.stop()
	}
	g.options.Mode, g.logs = mode, &lockedBuffer{}
	s := g.serving()
	again, e, api, err := start(context.Background(), &s)
	if err != nil {
		t.Fatalf("restart: %v", err)
	}
	g.stop = sync.OnceFunc(func() { e.Close(); _ = again.Close() })
	t.Cleanup(g.stop)
	if err := startSlowTools(s, e, api); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	return again, api.Handler()
}

func syncRun(t *testing.T, held kept, runID string) store.Run {
	t.Helper()
	run, _, err := held.LoadRun(runID)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

// unnamed makes a sync run one an older guard left, which recorded no store.
func unnamed(t *testing.T, g *wakeGuard, runID string) {
	t.Helper()
	s := g.serving()
	opened, err := startStore(t.Context(), &s)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = opened.Close() }()
	run := syncRun(t, opened, runID)
	run.KnowledgeStore = ""
	if err := opened.UpdateRun(run); err != nil {
		t.Fatal(err)
	}
}

// holdsEvery asks the guard itself what a sync would do now: nothing, as its store holds every document of the source
// with its current text.
func holdsEvery(t *testing.T, api http.Handler) {
	t.Helper()
	answer := apiPost(api, "/api/knowledge/sync/plan", `{"set":"`+syncSet+`"}`)
	var planned syncs.Planned
	if err := json.Unmarshal(answer.Body.Bytes(), &planned); err != nil {
		t.Fatalf("the plan gave %d %s", answer.Code, answer.Body.String())
	}
	report := planned.Report
	if report.Unchanged != syncDocs || len(report.New)+len(report.Changed)+len(report.Deleted) != 0 {
		t.Errorf("the guard holds %d of %d documents as they are, lacks %d and has %d older ones",
			report.Unchanged, syncDocs, len(report.New), len(report.Changed))
	}
}

func noneRunning(t *testing.T, held kept) {
	t.Helper()
	if left, err := held.Runs(store.RunRunning); err != nil || len(left) != 0 {
		t.Errorf("%d syncs stay shown as running (%v)", len(left), err)
	}
}

func liveDocuments(t *testing.T, held kept) []knowledgewire.DocumentRef {
	t.Helper()
	refs, err := held.knowledge.ListDocuments(t.Context(), knowledgewire.Scope{Tenant: knowledge.Tenant, Set: syncSet})
	if err != nil {
		t.Fatal(err)
	}
	return refs
}

// liveHoldsEvery checks that the live store holds each document of the source, with its current text and no other.
func liveHoldsEvery(t *testing.T, held kept) {
	t.Helper()
	set := &plan.Step{Set: syncSet, DataClass: "internal"}
	source := plan.KnowledgeSource{Kind: plan.SourceFolder, Location: policyFolder}
	listing, err := knowledge.Folder{FS: os.DirFS("."), Source: source}.Read(t.Context(), set)
	if err != nil {
		t.Fatal(err)
	}
	want, refs := map[string]string{}, liveDocuments(t, held)
	for _, doc := range listing.Docs {
		want[doc.Document] = doc.Version
	}
	if len(refs) != syncDocs || len(want) != syncDocs {
		t.Errorf("the live store holds %d of %d documents", len(refs), len(want))
	}
	for _, ref := range refs {
		if want[ref.Document] != ref.Version {
			t.Errorf("the live store holds an older text of %s", ref.Document)
		}
	}
}

// AC-14: a guard on fakes that was killed part way through a sync starts again with an empty fake store, reads every
// document in and completes the sync.
func TestAC14AKilledSyncOnFakesEndsWithEveryDocumentAfterTheRestart(t *testing.T) {
	g := leftGuard(t, engine.ModeFakes)
	runID := syncDyingOn(t, g, knowledgefake.New())
	again, api := inMode(t, g, engine.ModeFakes)
	run := syncRun(t, again, runID)
	if _, found, _ := again.loops.Checkpoint(t.Context(), runID, syncs.DocumentsStep); found ||
		run.Status != store.RunCompleted || run.KnowledgeStore != knowledgefake.Name {
		t.Errorf("the sync is %s on %q, a checkpoint was kept: %v", run.Status, run.KnowledgeStore, found)
	}
	holdsEvery(t, api)
	noneRunning(t, again)
}

// AC-16 AC-17: a live guard reads a sync that ran on fakes, and one that names no store and left a checkpoint, from the
// beginning, and is done only when its own store holds every document.
func TestAC16AC17ALiveGuardReadsASyncOfAnotherStoreFromTheBeginning(t *testing.T) {
	for name, older := range map[string]bool{"a sync of fakes": false, "a sync of an older guard": true} {
		t.Run(name, func(t *testing.T) {
			g := leftGuard(t, engine.ModeFakes)
			var runID string
			if older {
				runID = syncDyingOn(t, g, lasting{knowledgefake.New()})
				unnamed(t, g, runID)
			} else {
				runID = syncDyingOn(t, g, knowledgefake.New())
			}
			again, _ := inMode(t, g, engine.ModeLive)
			if run := syncRun(t, again, runID); run.Status != store.RunCompleted || run.KnowledgeStore != again.kind {
				t.Errorf("the sync is %s on %q: %s", run.Status, run.KnowledgeStore, run.Reason)
			}
			liveHoldsEvery(t, again)
			noneRunning(t, again)
		})
	}
}

// AC-19: a live guard goes on from the checkpoint of a sync that names its own store. A document of a page before it
// that changed meanwhile keeps its older text, as that page is not read again.
func TestAC19ALiveGuardGoesOnFromTheCheckpointOfItsOwnStore(t *testing.T) {
	g := leftGuard(t, engine.ModeLive)
	runID := syncDyingGuard(t, g)
	first := "knowledge/policies/part0/doc0000.md"
	writeFile(t, first, "# Policy 0\n\n## Rule\n\nChanged while the guard was down.\n")
	again, _ := inMode(t, g, engine.ModeLive)
	keptEveryDocument(t, again, syncRun(t, again, runID))
	writeFile(t, first, "# Policy 0\n\n## Rule\n\nRule 0 holds.\n")
	liveHoldsEvery(t, again)
	noneRunning(t, again)
}

// AC-139 AC-142: a guard on fakes makes good every older sync of the set, also beside a new one that a killed guard
// left, without touching the live store.
func TestAC139AC142AnOlderSyncOnFakesEndsFailedAndNamesTheSyncThatReadEveryDocument(t *testing.T) {
	for name, killed := range map[string]bool{"at the first start": false, "after a guard died between the two": true} {
		t.Run(name, func(t *testing.T) {
			g := leftGuard(t, engine.ModeLive)
			runID := syncDyingGuard(t, g)
			unnamed(t, g, runID)
			if killed {
				syncDyingOn(t, g, knowledgefake.New())
			}
			again, api := inMode(t, g, engine.ModeFakes)
			old := syncRun(t, again, runID)
			madeGood(t, again, old)
			if got := len(liveDocuments(t, again)); got != syncDieAt-1 {
				t.Errorf("the live store holds %d documents, want the %d it held", got, syncDieAt-1)
			}
			holdsEvery(t, api)
			noneRunning(t, again)
		})
	}
}

// madeGood checks that an old sync ended failed and names a completed sync on fakes. That one read every document: a
// resumed sync beside it may have stored them first, so its own count of stored ones may be 0.
func madeGood(t *testing.T, held kept, old store.Run) {
	t.Helper()
	if old.Status != store.RunFailed || !strings.Contains(old.Reason, "sync again in live mode") {
		t.Errorf("the old sync is %s: %s", old.Status, old.Reason)
	}
	all, err := held.Runs(store.RunCompleted)
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range all {
		if !strings.Contains(old.Reason, run.ID) {
			continue
		}
		if run.KnowledgeStore != knowledgefake.Name {
			t.Errorf("the named sync ran on %q", run.KnowledgeStore)
		}
		return
	}
	t.Errorf("the message names no completed sync: %s", old.Reason)
}

// AC-140 AC-141: a guard on fakes leaves a live sync running at each start and says so once; a live guard then goes on
// from the checkpoint and completes it.
func TestAC140AC141AGuardOnFakesLeavesALiveSyncForALiveGuard(t *testing.T) {
	g := leftGuard(t, engine.ModeLive)
	runID := syncDyingGuard(t, g)
	var before checkpoints.Checkpoint
	for at := range 2 {
		again, api := inMode(t, g, engine.ModeFakes)
		said := g.logs.String()
		if strings.Count(said, syncs.LeftMessage) != 1 || !strings.Contains(said, runID) {
			t.Errorf("start %d did not name the sync it left once: %s", at+1, said)
		}
		cp, found, err := again.loops.Checkpoint(t.Context(), runID, syncs.DocumentsStep)
		if at == 0 {
			before = cp
		}
		if run := syncRun(t, again, runID); run.Status != store.RunRunning || !found || err != nil ||
			cp.Count != before.Count || cp.Bookmark != before.Bookmark {
			t.Errorf("the sync is %s with the checkpoint %+v (%v)", run.Status, cp, err)
		}
		syncsAgain(t, api)
	}
	again, _ := inMode(t, g, engine.ModeLive)
	keptEveryDocument(t, again, syncRun(t, again, runID))
	liveHoldsEvery(t, again)
	noneRunning(t, again)
}

// syncsAgain plans and applies a sync of the set through the guard's API.
func syncsAgain(t *testing.T, api http.Handler) {
	t.Helper()
	var planned syncs.Planned
	answer := apiPost(api, "/api/knowledge/sync/plan", `{"set":"`+syncSet+`"}`)
	if err := json.Unmarshal(answer.Body.Bytes(), &planned); err != nil {
		t.Fatal(err)
	}
	answer = apiPost(api, "/api/knowledge/sync/apply", `{"set":"`+syncSet+`","token":"`+planned.Token+`"}`)
	if answer.Code != http.StatusOK {
		t.Errorf("a sync of the set on fakes gave %d %s", answer.Code, answer.Body.String())
	}
	holdsEvery(t, api)
}
