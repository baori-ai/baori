package syncs_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// errDead is every write of a guard process that died.
var errDead = errors.New("the guard process died")

// dyingRuns is the run store of a guard process that dies: once dead it keeps nothing more.
type dyingRuns struct {
	store.Store
	dead *atomic.Bool
}

const (
	syncMode      = "sync"
	internalClass = "internal"
)

func (d dyingRuns) SaveStep(runID, path string, res store.StepResult) error {
	if d.dead.Load() {
		return errDead
	}
	return d.Store.SaveStep(runID, path, res)
}

func (d dyingRuns) UpdateRun(run store.Run) error {
	if d.dead.Load() {
		return errDead
	}
	return d.Store.UpdateRun(run)
}

// dyingBook is the checkpoint book of the same process.
type dyingBook struct {
	checkpoints.Book
	dead *atomic.Bool
}

func (d dyingBook) Save(ctx context.Context, cp checkpoints.Checkpoint, items []checkpoints.Item) error {
	if d.dead.Load() {
		return errDead
	}
	return d.Book.Save(ctx, cp, items)
}

// writes counts each document's writes, and kills the process at one write when told.
type writes struct {
	wire.Driver
	mu     sync.Mutex
	counts map[string]int
	dieAt  int
	dead   *atomic.Bool
	n      int
}

func (w *writes) StoreDocument(ctx context.Context, tenant string, doc wire.Document) (int, int, error) {
	w.mu.Lock()
	w.n++
	if w.dieAt > 0 && w.n == w.dieAt {
		w.dead.Store(true)
		w.mu.Unlock()
		return 0, 0, errDead
	}
	w.counts[doc.Document]++
	w.mu.Unlock()
	return w.Driver.StoreDocument(ctx, tenant, doc)
}

// Declare says the store outlives the guard process, as the one of these tests does.
func (w *writes) Declare() wire.Declaration {
	declared := w.Driver.Declare()
	declared.Durable = true
	return declared
}

const largeDocs = 1200

// largeService syncs the large folder on a clock that stands still, so a checkpoint falls at the batch cap,
// never on a slow machine's wall time.
func largeService(driver wire.Driver, runs store.Store, book checkpoints.Book) *syncs.Service {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	files := fstest.MapFS{}
	for i := range largeDocs {
		files[fmt.Sprintf("%s/part%d/doc%04d.md", folder, i%3, i)] = &fstest.MapFile{
			Data: fmt.Appendf(nil, "# Policy %d\n\n## Rule\n\nRule %d holds.\n", i, i), ModTime: at,
		}
	}
	set := &plan.Step{
		ID: policiesName, Kind: plan.KindKnowledge, Set: policiesName, Verb: plan.VerbSearch, DataClass: internalClass,
		Sources: []plan.KnowledgeSource{{Kind: plan.SourceFolder, Location: folder}},
	}
	return &syncs.Service{
		Driver: driver, Folders: files, Runs: runs, Book: book,
		Now:   func() time.Time { return at },
		Sets:  func(name string) (*plan.Step, bool) { return set, name == policiesName },
		Audit: slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)),
	}
}

func keptVersions(t *testing.T, driver wire.Driver) map[string]string {
	t.Helper()
	refs, err := driver.ListDocuments(context.Background(), wire.Scope{Tenant: knowledge.Tenant, Set: policiesName})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, ref := range refs {
		out[ref.Document] = ref.Version
	}
	return out
}

func TestAC6Acceptance20ASyncRunWhoseGuardDiedGoesOnFromItsCheckpointWithNoDocumentWrittenTwice(t *testing.T) {
	whole := fake.New()
	uninterrupted := largeService(whole, memory.New(), checkpoints.NewInside())
	planned, _ := uninterrupted.Plan(t.Context(), policiesName)
	if _, err := uninterrupted.Apply(t.Context(), policiesName, planned.Token, false); err != nil {
		t.Fatal(err)
	}
	runs, book, dead := memory.New(), checkpoints.NewInside(), &atomic.Bool{}
	driver := &writes{Driver: fake.New(), counts: map[string]int{}, dieAt: 700, dead: dead}
	dying := largeService(driver, dyingRuns{Store: runs, dead: dead}, dyingBook{Book: book, dead: dead})
	planned, _ = dying.Plan(t.Context(), policiesName)
	if _, err := dying.Apply(t.Context(), policiesName, planned.Token, false); !errors.Is(err, errDead) {
		t.Fatalf("the dying sync gave %v", err)
	}
	left, _ := runs.Runs(store.RunRunning)
	if len(left) != 1 {
		t.Fatalf("the guard that died left %d sync runs running, want 1", len(left))
	}
	cp, ok, _ := book.Checkpoint(t.Context(), left[0].ID, syncs.DocumentsStep)
	if !ok || cp.Count < 500 || cp.Count >= 700 {
		t.Fatalf("the last checkpoint before the death is %+v, want a batch of at least 500 items", cp)
	}
	driver.dieAt = 0
	again := largeService(driver, runs, book)
	if !again.Owns(t.Context(), left[0]) {
		t.Fatal("a sync run found running must be resumed by the sync service")
	}
	run, steps, _ := runs.LoadRun(left[0].ID)
	if run.Status != store.RunCompleted || len(steps) != 1 {
		t.Fatalf("after the restart the sync run is %s with %d steps (%s)", run.Status, len(steps), run.Reason)
	}
	sameAsUninterrupted(t, driver, whole)
}

// sameAsUninterrupted checks a resumed sync keeps what the uninterrupted one keeps and wrote each document once.
func sameAsUninterrupted(t *testing.T, driver *writes, whole wire.Driver) {
	t.Helper()
	got, want := keptVersions(t, driver), keptVersions(t, whole)
	if len(got) != largeDocs || len(got) != len(want) {
		t.Fatalf("the resumed sync keeps %d documents, the uninterrupted one %d", len(got), len(want))
	}
	for name, version := range want {
		if got[name] != version {
			t.Fatalf("document %s differs from the uninterrupted sync", name)
		}
	}
	for name, n := range driver.counts {
		if n != 1 {
			t.Errorf("document %s was written %d times", name, n)
		}
	}
}

func TestAC6ASyncServiceOwnsOnlySyncRunsAndEndsOneItCannotResumeFailed(t *testing.T) {
	runs := memory.New()
	s := largeService(fake.New(), runs, checkpoints.NewInside())
	if s.Owns(t.Context(), store.Run{ID: "run_a", Agent: "triage"}) {
		t.Fatal("a run of an agent is the engine's")
	}
	gone := store.Run{ID: "run_gone", Agent: syncs.AgentOf("removed"), Mode: syncMode, Status: store.RunRunning}
	_ = runs.CreateRun(gone)
	if !s.Owns(t.Context(), gone) {
		t.Fatal("a sync run is the sync service's")
	}
	if run, _, _ := runs.LoadRun("run_gone"); run.Status != store.RunFailed || run.Reason == "" {
		t.Fatalf("a sync of a set no plan searches now must end failed with its sentence, got %+v", run)
	}
	fresh := store.Run{ID: "run_fresh", Agent: syncs.AgentOf(policiesName), Mode: syncMode, Status: store.RunRunning}
	_ = runs.CreateRun(fresh)
	resumed, err := s.Resume(t.Context(), fresh)
	if err != nil || resumed.Applied.Documents != largeDocs {
		t.Fatalf("a sync run with no checkpoint goes through from the start, got %+v (%v)", resumed.Applied, err)
	}
	broken := largeService(&writes{Driver: fake.New(), counts: map[string]int{}}, runs, brokenBook{})
	_ = runs.CreateRun(store.Run{ID: "run_broken", Agent: syncs.AgentOf(policiesName), Mode: syncMode})
	if _, err := broken.Resume(t.Context(), store.Run{ID: "run_broken", Agent: syncs.AgentOf(policiesName)}); err == nil {
		t.Fatal("a checkpoint book that cannot be read must fail the resumed sync")
	}
}

// brokenBook cannot be read.
type brokenBook struct{ checkpoints.Book }

func (brokenBook) Checkpoint(context.Context, string, string) (checkpoints.Checkpoint, bool, error) {
	return checkpoints.Checkpoint{}, false, checkpoints.ErrUnreachable
}

func (brokenBook) Forget(context.Context, string) error { return checkpoints.ErrUnreachable }
