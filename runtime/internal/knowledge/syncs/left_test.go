package syncs_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// liveName is the name of the store that outlives the guard in these tests.
const liveName = "embedded"

// named is a counting store under a name of its own, which outlives the guard.
type named struct{ *writes }

func (n named) Declare() wire.Declaration {
	declared := n.writes.Declare()
	declared.Driver, declared.Abilities.Meaning = liveName, true
	return declared
}

func live() named {
	return named{&writes{Driver: fake.New(), counts: map[string]int{}, dead: &atomic.Bool{}}}
}

// diedOn runs a large sync on a store until its guard dies at the 700th write, and gives the run it left.
func diedOn(t *testing.T, driver wire.Driver, counted *writes, runs store.Store, book checkpoints.Book) store.Run {
	t.Helper()
	counted.dieAt, counted.dead = 700, &atomic.Bool{}
	s := largeService(driver, dyingRuns{Store: runs, dead: counted.dead}, dyingBook{Book: book, dead: counted.dead})
	planned, err := s.Plan(t.Context(), policiesName)
	if err != nil {
		t.Fatal(err)
	}
	applied, err := s.Apply(t.Context(), policiesName, planned.Token, false)
	if !errors.Is(err, errDead) {
		t.Fatalf("the dying sync gave %v", err)
	}
	counted.dieAt = 0
	return loaded(t, runs, applied.Run)
}

func loaded(t *testing.T, runs store.Store, id string) store.Run {
	t.Helper()
	run, _, err := runs.LoadRun(id)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

// older makes a sync run one an older guard left: it names no store.
func older(t *testing.T, runs store.Store, run store.Run) store.Run {
	t.Helper()
	run.KnowledgeStore = ""
	if err := runs.UpdateRun(run); err != nil {
		t.Fatal(err)
	}
	return run
}

// session is the store of a guard on fakes, which keeps nothing past its process, counting writes.
type session struct {
	*fake.Driver
	counted *writes
}

func (s session) StoreDocument(ctx context.Context, tenant string, doc wire.Document) (int, int, error) {
	return s.counted.StoreDocument(ctx, tenant, doc)
}

func onFakes() session {
	driver := fake.New()
	return session{Driver: driver, counted: &writes{Driver: driver, counts: map[string]int{}, dead: &atomic.Bool{}}}
}

// AC-14: a sync on a store that keeps nothing past a restart keeps no checkpoint and records that store on its run, so
// the next guard on fakes reads every document again.
func TestAC14ASyncOnFakesKeepsNoCheckpointAndStartsOverWithEveryDocument(t *testing.T) {
	runs, book, first := memory.New(), checkpoints.NewInside(), onFakes()
	left := diedOn(t, first, first.counted, runs, book)
	if _, kept, _ := book.Checkpoint(t.Context(), left.ID, syncs.DocumentsStep); kept || left.KnowledgeStore != fake.Name {
		t.Fatalf("the sync kept a checkpoint (%v) or names the store %q", kept, left.KnowledgeStore)
	}
	again := onFakes()
	if !largeService(again, runs, book).Owns(t.Context(), left) {
		t.Fatal("the sync run was not taken")
	}
	if run := loaded(t, runs, left.ID); run.Status != store.RunCompleted || len(keptVersions(t, again)) != largeDocs {
		t.Errorf("the sync is %s with %d documents, want all %d", run.Status, len(keptVersions(t, again)), largeDocs)
	}
}

// AC-16 AC-17: a guard on a durable store reads a sync of fakes, and one that names no store, from the beginning. It
// writes what it lacks or what changed, and nothing it holds already, and asks for no embedding.
func TestAC16AC17ADurableStoreTrustsNoCheckpointOfAnotherStore(t *testing.T) {
	for name, unknown := range map[string]bool{"a sync of fakes": false, "a sync of an older guard": true} {
		t.Run(name, func(t *testing.T) { startsOverOnADurableStore(t, unknown) })
	}
}

func startsOverOnADurableStore(t *testing.T, unknown bool) {
	t.Helper()
	runs, book := memory.New(), checkpoints.NewInside()
	var left store.Run
	if unknown {
		was := live()
		left = older(t, runs, diedOn(t, was, was.writes, runs, book))
	} else {
		was := onFakes()
		left = diedOn(t, was, was.counted, runs, book)
	}
	if _, kept, _ := book.Checkpoint(t.Context(), left.ID, syncs.DocumentsStep); kept != unknown {
		t.Fatalf("a checkpoint was kept: %v", kept)
	}
	now := live()
	s := largeService(now, runs, book)
	s.Pricing, s.Embed = atAPrice, refusesToEmbed(t)
	same, changed := holdsAlready(t, s, now)
	s.Owns(t.Context(), left)
	run := loaded(t, runs, left.ID)
	if run.Status != store.RunCompleted || run.KnowledgeStore != liveName || len(keptVersions(t, now)) != largeDocs {
		t.Errorf("the sync is %s on %q with %d documents", run.Status, run.KnowledgeStore, len(keptVersions(t, now)))
	}
	if now.counts[same] != 0 || now.counts[changed] != 1 || len(now.counts) != largeDocs-1 {
		t.Errorf("the unchanged document was written %d times and the changed one %d times, %d in all",
			now.counts[same], now.counts[changed], len(now.counts))
	}
}

func atAPrice(*plan.Step) *knowledge.Pricing {
	return &knowledge.Pricing{Model: "small", Dimensions: 3, Cost: func(int) *events.Cost { return nil }}
}

func refusesToEmbed(t *testing.T) func(*plan.Step) knowledge.Embedder {
	t.Helper()
	return func(*plan.Step) knowledge.Embedder {
		return func(context.Context, []string) ([][]float64, *events.Cost, error) {
			t.Error("a resumed sync asked for an embedding")
			return nil, nil, errDead
		}
	}
}

// holdsAlready gives the store one document with the text the source has, whose vectors wait, and one with another
// text, past the writes it counts.
func holdsAlready(t *testing.T, s *syncs.Service, now named) (string, string) {
	t.Helper()
	sources, err := knowledge.Folder{FS: s.Folders, Source: plan.KnowledgeSource{Location: folder}}.Read(
		t.Context(), &plan.Step{Set: policiesName, DataClass: internalClass})
	if err != nil {
		t.Fatal(err)
	}
	same, changed := sources.Docs[0], sources.Docs[1]
	same.Version += "+words"
	changed.Version = "an older text"
	for _, doc := range []wire.Document{same, changed} {
		if _, _, err := now.Driver.StoreDocument(t.Context(), knowledge.Tenant, doc); err != nil {
			t.Fatal(err)
		}
	}
	return same.Document, changed.Document
}

// AC-139: a guard on fakes reads the set again in a new sync and then ends the one that names no store as failed, with
// the new one's id and what to do when the old one was live.
func TestAC139AnOlderSyncOnFakesIsMadeGoodByANewOne(t *testing.T) {
	for name, checkpointed := range map[string]bool{"with a checkpoint": true, "with none": false} {
		t.Run(name, func(t *testing.T) { madeGoodOnFakes(t, checkpointed) })
	}
}

func madeGoodOnFakes(t *testing.T, checkpointed bool) {
	t.Helper()
	runs, book, was := memory.New(), checkpoints.NewInside(), live()
	left := older(t, runs, diedOn(t, was, was.writes, runs, book))
	if !checkpointed {
		if err := book.Forget(t.Context(), left.ID); err != nil {
			t.Fatal(err)
		}
	}
	now := onFakes()
	largeService(now, runs, book).Owns(t.Context(), left)
	old := loaded(t, runs, left.ID)
	made := namedIn(t, runs, old.Reason)
	if old.Status != store.RunFailed || !strings.Contains(old.Reason, "sync again in live mode") {
		t.Errorf("the old sync is %s: %s", old.Status, old.Reason)
	}
	if made.Status != store.RunCompleted || made.KnowledgeStore != fake.Name ||
		len(keptVersions(t, now)) != largeDocs || len(was.counts) != 699 {
		t.Errorf("the new sync is %+v with %d documents", made, len(keptVersions(t, now)))
	}
}

// namedIn is the run whose id a sentence names.
func namedIn(t *testing.T, runs store.Store, sentence string) store.Run {
	t.Helper()
	all, err := runs.Runs("")
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range all {
		if strings.Contains(sentence, run.ID) {
			return run
		}
	}
	t.Fatalf("the sentence names no run: %s", sentence)
	return store.Run{}
}

// AC-139: when the new sync fails too, the old one's sentence says so, and a guard that stops between the two leaves
// the old one running for the next start.
func TestAC139TheOldSyncSaysThatTheNewOneFailedAndStaysWhenTheGuardStops(t *testing.T) {
	runs, book, was := memory.New(), checkpoints.NewInside(), live()
	left := older(t, runs, diedOn(t, was, was.writes, runs, book))
	stopped, stop := context.WithCancel(t.Context())
	halfway := onFakes()
	s := largeService(stoppingAt{halfway, stop}, runs, book)
	s.Owns(stopped, left)
	if run := loaded(t, runs, left.ID); run.Status != store.RunRunning {
		t.Fatalf("a guard that stopped ended the old sync as %s: %s", run.Status, run.Reason)
	}
	broken := onFakes()
	broken.counted.dieAt = 10
	largeService(broken, runs, book).Owns(t.Context(), left)
	old := loaded(t, runs, left.ID)
	if old.Status != store.RunFailed || !strings.Contains(old.Reason, "failed: ") ||
		namedIn(t, runs, old.Reason).Status != store.RunFailed {
		t.Errorf("the old sync is %s: %s", old.Status, old.Reason)
	}
}

// stoppingAt is a store under which the guard is told to stop at its first write.
type stoppingAt struct {
	session
	stop context.CancelFunc
}

func (s stoppingAt) StoreDocument(ctx context.Context, _ string, _ wire.Document) (int, int, error) {
	s.stop()
	return 0, 0, ctx.Err()
}

// AC-140: a guard on fakes leaves a sync of a durable store as it is and says so once, however often its sweep finds
// it, and the set can still be synced there.
func TestAC140AGuardOnFakesLeavesASyncOfADurableStoreAndSaysSoOnce(t *testing.T) {
	runs, book, was := memory.New(), checkpoints.NewInside(), live()
	left := diedOn(t, was, was.writes, runs, book)
	before, _, _ := book.Checkpoint(t.Context(), left.ID, syncs.DocumentsStep)
	for range 2 {
		leavesItOnFakes(t, largeService(onFakes(), runs, book), left)
	}
	after, kept, _ := book.Checkpoint(t.Context(), left.ID, syncs.DocumentsStep)
	if run := loaded(t, runs, left.ID); run.Status != store.RunRunning || !kept || after.Count != before.Count ||
		after.Bookmark != before.Bookmark {
		t.Errorf("the sync is %s with the checkpoint %+v, want it as it was: %+v", run.Status, after, before)
	}
	largeService(was, runs, book).Owns(t.Context(), left)
	if run := loaded(t, runs, left.ID); run.Status != store.RunCompleted || len(keptVersions(t, was)) != largeDocs {
		t.Errorf("AC-141 the live guard left the sync %s with %d documents", run.Status, len(keptVersions(t, was)))
	}
	for name, n := range was.counts {
		if n != 1 {
			t.Errorf("AC-141 document %s was written %d times", name, n)
		}
	}
}

func leavesItOnFakes(t *testing.T, s *syncs.Service, left store.Run) {
	t.Helper()
	var logs bytes.Buffer
	s.Audit = slog.New(slog.NewJSONHandler(&logs, nil))
	for range 3 {
		if !s.Owns(t.Context(), left) {
			t.Fatal("a sync run is never the engine's")
		}
	}
	if said := logs.String(); strings.Count(said, syncs.LeftMessage) != 1 || !strings.Contains(said, left.ID) {
		t.Errorf("the guard said %q, want one line that names the sync", said)
	}
	planned, err := s.Plan(t.Context(), policiesName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(t.Context(), policiesName, planned.Token, false); err != nil {
		t.Errorf("the set cannot be synced on fakes: %v", err)
	}
}

// The sweep finds a sync running that this very process is at work on, and leaves it alone.
func TestTheSweepLeavesASyncThisProcessIsAtWorkOn(t *testing.T) {
	runs, now := memory.New(), live()
	sweeping := &sweeps{named: now}
	s := largeService(sweeping, runs, checkpoints.NewInside())
	sweeping.sweep = func() {
		found, err := runs.Runs(store.RunRunning)
		if err != nil || len(found) != 1 || !s.Owns(t.Context(), found[0]) {
			t.Fatalf("the sweep found %+v (%v)", found, err)
		}
		sweeping.seen = loaded(t, runs, found[0].ID).Status
	}
	planned, err := s.Plan(t.Context(), policiesName)
	if err != nil {
		t.Fatal(err)
	}
	applied, err := s.Apply(t.Context(), policiesName, planned.Token, false)
	if err != nil || sweeping.seen != store.RunRunning || loaded(t, runs, applied.Run).Status != store.RunCompleted {
		t.Errorf("after the sweep the sync was %s, and ended with %v", sweeping.seen, err)
	}
}

// sweeps is a store under which the guard's sweep comes by at the first write.
type sweeps struct {
	named
	sweep func()
	seen  string
}

func (s *sweeps) StoreDocument(ctx context.Context, tenant string, doc wire.Document) (int, int, error) {
	if s.seen == "" {
		s.sweep()
	}
	return s.named.StoreDocument(ctx, tenant, doc)
}
