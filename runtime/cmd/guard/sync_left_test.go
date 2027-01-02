package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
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

// lasting is a store in memory that says it outlives the guard, as an older guard on fakes took its own to be.
type lasting struct{ knowledgewire.Driver }

func (l lasting) Declare() knowledgewire.Declaration {
	declared := l.Driver.Declare()
	declared.Durable = true
	return declared
}

// leftGuard is a guard whose folder holds the set.
func leftGuard(t *testing.T, mode string) *wakeGuard {
	t.Helper()
	g := newWakeGuard(t, map[string]string{"helpdesk": syncPlan}, `[]`)
	g.options.Mode = mode
	for i := range leftDocs {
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
	if report.Unchanged != leftDocs || len(report.New)+len(report.Changed)+len(report.Deleted) != 0 {
		t.Errorf("the guard holds %d of %d documents as they are, lacks %d and has %d older ones",
			report.Unchanged, leftDocs, len(report.New), len(report.Changed))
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
	if len(refs) != leftDocs || len(want) != leftDocs {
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
	runID := syncDyingOn(t, g, leftDieAt, knowledgefake.New())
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
				runID = syncDyingOn(t, g, leftDieAt, lasting{knowledgefake.New()})
				unnamed(t, g, runID)
			} else {
				runID = syncDyingOn(t, g, leftDieAt, knowledgefake.New())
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
	runID := syncDyingGuard(t, g, leftDieAt)
	first := "knowledge/policies/part0/doc0000.md"
	writeFile(t, first, "# Policy 0\n\n## Rule\n\nChanged while the guard was down.\n")
	again, _ := inMode(t, g, engine.ModeLive)
	keptEveryDocument(t, again, syncRun(t, again, runID), leftDocs)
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
			runID := syncDyingGuard(t, g, leftDieAt)
			unnamed(t, g, runID)
			if killed {
				syncDyingOn(t, g, leftDieAt, knowledgefake.New())
			}
			again, api := inMode(t, g, engine.ModeFakes)
			old := syncRun(t, again, runID)
			madeGood(t, again, old)
			if got := len(liveDocuments(t, again)); got != leftDieAt-1 {
				t.Errorf("the live store holds %d documents, want the %d it held", got, leftDieAt-1)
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
	runID := syncDyingGuard(t, g, leftDieAt)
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
	keptEveryDocument(t, again, syncRun(t, again, runID), leftDocs)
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
