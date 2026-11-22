package replay_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	kfake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/replay"
	memfake "github.com/baori-ai/baori/runtime/internal/memory/fake"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// guardKnowledge is the guard's knowledge: one document of the policies set the candidate holds again, and another.
func guardKnowledge(t *testing.T) *kfake.Driver {
	t.Helper()
	driver := kfake.New()
	for id, text := range map[string]string{docRefunds: "refunds take 30 days", "shipping": "refunds ship back free"} {
		document := kwire.Document{Set: setPolicies, Document: id, Passages: []kwire.Passage{{Text: text, Document: id}}}
		if _, _, err := driver.StoreDocument(context.Background(), tenant, document); err != nil {
			t.Fatal(err)
		}
	}
	return driver
}

func warmTone() memwire.Body { return memwire.Body{Fields: map[string]any{fieldTone: toneWarm}} }

func memoryKey(memory, digest string) memwire.Key {
	return memwire.Key{Tenant: tenant, Memory: memory, SubjectKind: "customer", SubjectDigest: digest}
}

// guardMemory is the guard's memory: one record the candidate changes a field of, and another.
func guardMemory(t *testing.T) *memfake.Driver {
	t.Helper()
	driver := memfake.New()
	for _, key := range []memwire.Key{memoryKey("prefs", "d1"), memoryKey("notes", "d1")} {
		put := memwire.Put{Key: key, Body: memwire.Body{Fields: map[string]any{fieldTone: "formal", "lang": "en"}}}
		if _, err := driver.PutIfVersion(context.Background(), put); err != nil {
			t.Fatal(err)
		}
	}
	return driver
}

func refundPlanOf(context.Context, string) (*plan.Plan, error) {
	return plan.Decode(strings.NewReader(planText))
}

// @obligation AC-73
// TestATrialRunsOnTheGuardsKnowledgeWithTheCandidateInFront replays through a base over the guard's knowledge and
// memory: the trial's run store is its own, a search finds the candidate's passage in place of the guard's document
// it holds again and the guard's other document after it, the candidate's memory field sits over the guard's record,
// and nothing the trial writes reaches the guard's stores.
func TestATrialRunsOnTheGuardsKnowledgeWithTheCandidateInFront(t *testing.T) {
	ctx := context.Background()
	known, remembered := guardKnowledge(t), guardMemory(t)
	guardStore := storetest.Open(t)
	base := replay.Base{
		Plans:     func(string) (*plan.Plan, error) { return refundPlanOf(ctx, agent) },
		Engine:    engine.Options{Store: guardStore, Logger: slog.New(slog.DiscardHandler), PageSize: 7},
		Knowledge: &knowledgestep.Store{Driver: known, Name: kfake.Name},
		Memory:    &memorystep.Store{Driver: remembered, Name: memfake.Name},
	}
	trial := replay.Trial{Tenant: tenant, Agent: agent, Candidate: replay.Candidate{
		Knowledge: []kwire.Document{{Set: setPolicies, Document: docRefunds, Passages: []kwire.Passage{
			{Text: policy + " refunds", Document: docRefunds},
		}}},
		Memory: []memwire.Put{{Key: memoryKey("prefs", "d1"), Body: warmTone()}},
	}}
	options, err := base.Options(ctx, trial)
	if err != nil {
		t.Fatal(err)
	}
	if options.Store == nil || options.Store == guardStore || options.PageSize != 7 || options.Channels != nil {
		t.Fatalf("the trial's options are %+v", options)
	}
	checkCandidateInFront(t, options)
	checkTrialWritesStay(t, options, known, remembered)
	if _, err := base.Runner().Plan(ctx, agent); err != nil {
		t.Fatalf("the runner read no plan: %v", err)
	}
}

// checkCandidateInFront finds the candidate's passage before the guard's other document, and its memory field over
// the guard's record.
func checkCandidateInFront(t *testing.T, options engine.Options) {
	t.Helper()
	ctx := context.Background()
	search := kwire.Search{Tenant: tenant, Set: setPolicies, Words: docRefunds}
	found, err := options.Knowledge.Driver.SearchWords(ctx, search)
	if err != nil || len(found) != 2 || found[0].Text != policy+" refunds" || found[1].Document != "shipping" {
		t.Fatalf("the trial's search found %+v (%v)", found, err)
	}
	record, held, err := options.Memory.Driver.Get(ctx, memoryKey("prefs", "d1"))
	if err != nil || !held || record.Body.Fields[fieldTone] != toneWarm || record.Body.Fields["lang"] != "en" ||
		record.Version != 2 {
		t.Fatalf("the trial's record is %+v (%v)", record, err)
	}
}

// checkTrialWritesStay writes, deletes and counts through the trial's stores, and finds the guard's unchanged.
func checkTrialWritesStay(t *testing.T, options engine.Options, known *kfake.Driver, remembered *memfake.Driver) {
	t.Helper()
	ctx := context.Background()
	k, m := options.Knowledge.Driver, options.Memory.Driver
	scope := kwire.Scope{Tenant: tenant, Set: setPolicies}
	if _, err := k.DeleteDocument(ctx, scope, docRefunds); err != nil {
		t.Fatal(err)
	}
	if _, err := k.DeleteSubject(ctx, tenant, "customer", "d1"); err != nil {
		t.Fatal(err)
	}
	if counted, err := k.Count(ctx, scope); err != nil || counted.Documents != 2 || k.Declare().Driver != kfake.Name {
		t.Fatalf("the trial counted %+v (%v)", counted, err)
	}
	if guard, _ := known.Count(ctx, scope); guard.Documents != 2 {
		t.Fatalf("the guard holds %+v", guard)
	}
	if _, err := k.SearchMeaning(ctx, kwire.Search{Tenant: tenant, Set: setPolicies}); err == nil {
		t.Fatal("the fake searched by meaning")
	}
	checkMemoryStays(t, m, remembered)
}

func checkMemoryStays(t *testing.T, m memwire.Driver, remembered *memfake.Driver) {
	t.Helper()
	ctx := context.Background()
	if put, _ := m.PutIfVersion(ctx, memwire.Put{Key: memoryKey("prefs", "d1"), Expected: 1}); put.Outcome !=
		memwire.OutcomeConflict {
		t.Fatalf("a stale put gave %+v", put)
	}
	expired := time.Unix(1, 0)
	fresh := memwire.Put{Key: memoryKey("fresh", "d1"), Expires: &expired}
	if put, _ := m.PutIfVersion(ctx, fresh); put.Outcome != memwire.OutcomeStored {
		t.Fatalf("a new put gave %+v", put)
	}
	if n, _ := m.Count(ctx, memwire.CountOf{Tenant: tenant}); n != 3 {
		t.Fatalf("the trial counted %d records", n)
	}
	if keys, _ := m.ScanExpired(ctx, memwire.Scan{Tenant: tenant, Now: time.Unix(2, 0), Limit: 1}); len(keys) != 1 {
		t.Fatalf("the trial found %v expired", keys)
	}
	checkTrialDeletes(t, m, remembered)
}

// checkTrialDeletes deletes a record once, then the subject, through the trial's memory, and finds the guard's kept.
func checkTrialDeletes(t *testing.T, m memwire.Driver, remembered *memfake.Driver) {
	t.Helper()
	ctx := context.Background()
	if removed, _ := m.Delete(ctx, memoryKey("notes", "d1")); removed != 1 {
		t.Fatal("the trial deleted nothing")
	}
	if removed, _ := m.Delete(ctx, memoryKey("notes", "d1")); removed != 0 {
		t.Fatal("the trial deleted a record twice")
	}
	if _, held, _ := m.Get(ctx, memoryKey("notes", "d1")); held {
		t.Fatal("a record the trial deleted is still read")
	}
	if n, _ := m.Count(ctx, memwire.CountOf{Tenant: tenant}); n != 2 {
		t.Fatalf("after a delete the trial counted %d records", n)
	}
	subject := memwire.Subject{Tenant: tenant, SubjectKind: "customer", SubjectDigest: "d1"}
	if removed, _ := m.DeleteSubject(ctx, subject); removed != 2 {
		t.Fatalf("the trial erased %d records", removed)
	}
	if left, _ := m.ListSubject(ctx, subject); len(left) != 0 || m.Declare().Driver != memfake.Name {
		t.Fatalf("the trial still lists %+v", left)
	}
	if guard, _ := remembered.ListSubject(ctx, subject); len(guard) != 2 || guard[1].Body.Fields[fieldTone] != "formal" {
		t.Fatalf("the guard's memory changed: %+v", guard)
	}
}

// @obligation AC-73
// TestABaseWithNothingRunsOnItsOwnFakes runs a whole trial through the runner of a base with no guard knowledge or
// memory, and fails a base that has no plans loaded.
func TestABaseWithNothingRunsOnItsOwnFakes(t *testing.T) {
	ctx := context.Background()
	table, tools := trackerTable()
	stub := workertest.New()
	stub.On("", workertest.Script{Output: func(req wire.OutputRequest) (wire.OutputResponse, error) {
		return wire.OutputResponse{Output: map[string]any{"found": req.Context["search"]}}, nil
	}})
	base := replay.Base{
		Plans:  func(string) (*plan.Plan, error) { return refundPlanOf(ctx, agent) },
		Engine: engine.Options{Worker: stub, Connections: table, Tools: tools, Logger: slog.New(slog.DiscardHandler)},
	}
	trialCase := caseOf(exposed, learning.SortExposing, `[{"tool":"search_issues","output":{"issues":4}}]`, `{}`)
	recorded, err := replay.NewRecorded(trialCase.Answers)
	if err != nil {
		t.Fatal(err)
	}
	trial := replay.Trial{Tenant: tenant, Agent: agent, Case: trialCase, Tools: recorded, Candidate: replay.Candidate{
		Memory: []memwire.Put{{Key: memoryKey("prefs", "d2"), Body: warmTone()}},
	}}
	out, err := base.Runner().Run(ctx, trial)
	if err != nil || !strings.Contains(string(out), `"issues":4`) {
		t.Fatalf("the trial gave %s (%v)", out, err)
	}
	if _, err := (replay.Base{}).Runner().Run(ctx, trial); !errors.Is(err, replay.ErrNoPlans) {
		t.Fatalf("a base with no plans gave %v", err)
	}
}

// brokenMemory is a guard memory driver that answers nothing.
type brokenMemory struct{ memwire.Driver }

var errBroken = errors.New("the memory cannot be read")

func (brokenMemory) Get(context.Context, memwire.Key) (memwire.Record, bool, error) {
	return memwire.Record{}, false, errBroken
}

func (brokenMemory) ListSubject(context.Context, memwire.Subject) ([]memwire.Record, error) {
	return nil, errBroken
}

func (brokenMemory) ScanExpired(context.Context, memwire.Scan) ([]memwire.Key, error) {
	return nil, errBroken
}

func (brokenMemory) Count(context.Context, memwire.CountOf) (int, error) { return 0, errBroken }

// TestATrialFailsWhenTheGuardsMemoryCannotBeRead fails the candidate's placing and every read of a trial whose
// guard memory cannot be read, and cuts a trial's search at its limit.
func TestATrialFailsWhenTheGuardsMemoryCannotBeRead(t *testing.T) {
	ctx := context.Background()
	broken := replay.Base{Memory: &memorystep.Store{Driver: brokenMemory{memfake.New()}}}
	placed := replay.Trial{Tenant: tenant, Candidate: replay.Candidate{Memory: []memwire.Put{{Key: memoryKey("p", "d")}}}}
	if _, err := broken.Options(ctx, placed); !errors.Is(err, errBroken) {
		t.Fatalf("placing over a broken memory gave %v", err)
	}
	options, err := broken.Options(ctx, replay.Trial{Tenant: tenant})
	if err != nil {
		t.Fatal(err)
	}
	m := options.Memory.Driver
	subject := memwire.Subject{Tenant: tenant}
	if _, err := m.PutIfVersion(ctx, memwire.Put{Key: memoryKey("p", "d")}); !errors.Is(err, errBroken) {
		t.Errorf("a put gave %v", err)
	}
	if _, err := m.DeleteSubject(ctx, subject); !errors.Is(err, errBroken) {
		t.Errorf("an erase gave %v", err)
	}
	if _, err := m.ScanExpired(ctx, memwire.Scan{Tenant: tenant}); !errors.Is(err, errBroken) {
		t.Errorf("a scan gave %v", err)
	}
	if _, err := m.Count(ctx, memwire.CountOf{Tenant: tenant}); !errors.Is(err, errBroken) {
		t.Errorf("a count gave %v", err)
	}
	checkSearchCut(t)
}

// checkSearchCut cuts a trial's search at its limit, the trial's own document first.
func checkSearchCut(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	known := replay.Base{Knowledge: &knowledgestep.Store{Driver: guardKnowledge(t)}}
	options, err := known.Options(ctx, replay.Trial{Tenant: tenant})
	if err != nil {
		t.Fatal(err)
	}
	k := options.Knowledge.Driver
	extra := kwire.Document{Set: setPolicies, Document: "extra", Passages: []kwire.Passage{{Text: "refunds extra"}}}
	if stored, _, err := k.StoreDocument(ctx, tenant, extra); err != nil || stored != 1 {
		t.Fatalf("the trial stored %d (%v)", stored, err)
	}
	search := kwire.Search{Tenant: tenant, Set: setPolicies, Words: docRefunds, Limit: 1}
	if found, _ := k.SearchWords(ctx, search); len(found) != 1 || found[0].Text != "refunds extra" {
		t.Fatalf("a search cut at one found %+v", found)
	}
}
