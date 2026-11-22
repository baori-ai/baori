package hooks_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	hc "github.com/baori-ai/baori/runtime/internal/hooks/hookscheck"
	"github.com/baori-ai/baori/runtime/internal/hooks/hookstest"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/memory"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

func docRef(name string) hooks.EntryRef {
	return hooks.EntryRef{Tenant: knowledge.Tenant, Family: hooks.FamilyKnowledge, Set: hc.Set, Entry: name}
}

func learnedPut(t *testing.T, layer *hooks.Hooked, id string, expected int, state string) {
	t.Helper()
	put := memwire.Put{Key: hc.KeyOf(id), Expected: expected, Body: hc.Body("topic " + id)}
	if _, err := layer.Put(context.Background(), put, hc.Learned(state)); err != nil {
		t.Fatalf("the learned put: %v", err)
	}
}

func learnedDoc(t *testing.T, layer *hooks.Hooked, name string, state string) {
	t.Helper()
	if _, err := layer.StoreLearned(context.Background(), knowledge.Tenant, hc.Document(name, "a learned "+name, false),
		hc.Learned(state)); err != nil {
		t.Fatalf("the learned document: %v", err)
	}
}

// TestALayerWithoutADriverOrAPersonRefusesEveryCall refuses each call of a family the layer has no driver of, a
// change naming no person, and a reference that is not one the layer gave.
func TestALayerWithoutADriverOrAPersonRefusesEveryCall(t *testing.T) {
	ctx, layer := context.Background(), hooks.New(nil, nil, hookstest.NewVersions(), nil)
	_, _, err := layer.Get(ctx, hc.KeyOf("c"))
	wantErr(t, err, hooks.ErrNoDriver, "a get")
	_, err = layer.Put(ctx, memwire.Put{Key: hc.KeyOf("c")}, hc.Learned(""))
	wantErr(t, err, hooks.ErrNoDriver, "a put")
	_, err = layer.StoreLearned(ctx, knowledge.Tenant, hc.Document("d", "t", false), hc.Learned(""))
	wantErr(t, err, hooks.ErrNoDriver, "a learned document")
	_, err = layer.SearchWords(ctx, hc.Words("t"))
	wantErr(t, err, hooks.ErrNoDriver, "a words search")
	_, err = layer.SearchMeaning(ctx, hc.Words("t"))
	wantErr(t, err, hooks.ErrNoDriver, "a meaning search")
	_, err = layer.Undo(ctx, hooks.MemoryRef(hc.KeyOf("c")), hc.Approver)
	wantErr(t, err, hooks.ErrNoDriver, "a memory undo")
	_, err = layer.Undo(ctx, docRef("d"), hc.Approver)
	wantErr(t, err, hooks.ErrNoDriver, "a knowledge undo")
	_, err = layer.Undo(ctx, hooks.EntryRef{Family: "cache"}, hc.Approver)
	wantErr(t, err, hooks.ErrBadRef, "an undo of another family")
	_, err = layer.Undo(ctx, hooks.EntryRef{Family: hooks.FamilyMemory, Set: "a", Entry: "b|c|d"}, hc.Approver)
	wantErr(t, err, hooks.ErrBadRef, "an undo of a forged memory entry")
	_, err = layer.Approve(ctx, docRef("d"), " ")
	wantErr(t, err, hooks.ErrProvenance, "an approval naming no person")
	_, _, err = layer.Learned(ctx, knowledge.Tenant, "", "", 0)
	wantErr(t, err, hooks.ErrNoList, "a list over versions that cannot list")
}

// TestAnEntryNeverWrittenOrNoLongerKeptCannotBeUndone refuses the undo of an entry that is not there, and of one
// whose earlier version was never kept because only an agent wrote it.
func TestAnEntryNeverWrittenOrNoLongerKeptCannotBeUndone(t *testing.T) {
	ctx, s := context.Background(), fakeStores()
	layer := hc.Layer(s)
	_, err := layer.Undo(ctx, hooks.MemoryRef(hc.KeyOf("nobody")), hc.Approver)
	wantErr(t, err, hooks.ErrNoEntry, "the undo of a missing record")
	_, err = layer.Undo(ctx, docRef("nothing"), hc.Approver)
	wantErr(t, err, hooks.ErrNoEntry, "the undo of a missing document")
	for expected := range 2 {
		put := memwire.Put{Key: hc.KeyOf("agent"), Expected: expected, Body: hc.Body("an agent's")}
		if _, err := layer.MemoryDriver().PutIfVersion(ctx, put); err != nil {
			t.Fatal(err)
		}
	}
	_, err = layer.Undo(ctx, hooks.MemoryRef(hc.KeyOf("agent")), hc.Approver)
	wantErr(t, err, hooks.ErrNoEntry, "the undo of an agent's record")
	learnedPut(t, layer, "stale", 0, hooks.StateApproved)
	result, err := layer.Put(ctx, memwire.Put{Key: hc.KeyOf("stale"), Expected: 3, Body: hc.Body("late")},
		hc.Learned(hooks.StateApproved))
	if err != nil || result.Outcome != memwire.OutcomeConflict || result.Version != 1 {
		t.Errorf("a put on a stale version gave %+v %v", result, err)
	}
}

// @obligation AC-39
// TestAnErasedSubjectNeverComesBack refuses a learned write, a learned document and an undo about a subject whose
// do-not-remember marker is set.
func TestAnErasedSubjectNeverComesBack(t *testing.T) {
	ctx, s := context.Background(), fakeStores()
	layer := hc.Layer(s)
	learnedPut(t, layer, "gone", 0, hooks.StateApproved)
	doc := hc.Document("about-gone", "about a person", false)
	doc.SubjectKind, doc.SubjectDigest = hc.Customer, hc.KeyOf("gone").SubjectDigest
	if _, err := layer.StoreLearned(ctx, knowledge.Tenant, doc, hc.Learned(hooks.StateApproved)); err != nil {
		t.Fatal(err)
	}
	key := hc.KeyOf("gone")
	subject := memwire.Subject{Tenant: key.Tenant, SubjectKind: key.SubjectKind, SubjectDigest: key.SubjectDigest}
	if err := memory.Mark(ctx, s.Memory, subject, hc.Now()); err != nil {
		t.Fatal(err)
	}
	_, err := layer.Put(ctx, memwire.Put{Key: key, Expected: 1, Body: hc.Body("again")}, hc.Learned(""))
	wantErr(t, err, hooks.ErrErased, "a learned write about an erased subject")
	_, err = layer.StoreLearned(ctx, knowledge.Tenant, doc, hc.Learned(""))
	wantErr(t, err, hooks.ErrErased, "a learned document about an erased subject")
	_, err = layer.Undo(ctx, hooks.MemoryRef(key), hc.Approver)
	wantErr(t, err, hooks.ErrErased, "the undo of an erased record")
	_, err = layer.Undo(ctx, docRef("about-gone"), hc.Approver)
	wantErr(t, err, hooks.ErrErased, "the undo of an erased document")
}

// TestSwitchingOffHidesAnEntryAsANewVersion switches a learned memory entry and a learned document off and finds them
// hidden as new versions, and an undo turns them on again.
func TestSwitchingOffHidesAnEntryAsANewVersion(t *testing.T) {
	ctx, s := context.Background(), fakeStores()
	layer := hc.Layer(s)
	learnedPut(t, layer, "off", 0, hooks.StateApproved)
	learnedDoc(t, layer, "off", hooks.StateApproved)
	for _, ref := range []hooks.EntryRef{hooks.MemoryRef(hc.KeyOf("off")), docRef("off")} {
		off, err := layer.SwitchOff(ctx, ref, hc.Approver)
		if err != nil || off.Version != 2 || off.Provenance.State != hooks.StateWaiting {
			t.Errorf("switching %s off gave %+v %v", ref.Family, off, err)
		}
	}
	if _, found, _ := layer.Get(ctx, hc.KeyOf("off")); found {
		t.Error("a switched off record is still read")
	}
	if passages, _ := layer.SearchWords(ctx, hc.Words("learned off")); len(passages) != 0 {
		t.Errorf("a switched off document is still read: %+v", passages)
	}
	if _, err := layer.Undo(ctx, hooks.MemoryRef(hc.KeyOf("off")), hc.Approver); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := layer.Get(ctx, hc.KeyOf("off")); !found {
		t.Error("the undo of a switch off left the record hidden")
	}
}

// TestFailuresUnderTheLayerAreReported carries every failure of a driver or of the versions out of the layer.
func TestFailuresUnderTheLayerAreReported(t *testing.T) {
	ctx, s := context.Background(), fakeStores()
	down := hooks.New(downMemory{Driver: s.Memory, gets: true, lists: true}, downKnowledge{s.Knowledge},
		downVersions{Versions: s.Versions, lists: true}, hc.Now)
	_, _, err := down.Get(ctx, hc.KeyOf("c"))
	wantErr(t, err, errDown, "a get over a failing store")
	_, err = down.Put(ctx, memwire.Put{Key: hc.KeyOf("c")}, hc.Learned(""))
	wantErr(t, err, errDown, "a put over a failing store")
	_, err = down.MemoryDriver().ListSubject(ctx, memwire.Subject{Tenant: "default"})
	wantErr(t, err, errDown, "a list over a failing store")
	_, err = down.StoreLearned(ctx, knowledge.Tenant, hc.Document("d", "t", false), hc.Learned(""))
	wantErr(t, err, errDown, "a learned document over failing versions")
	_, err = down.Undo(ctx, docRef("d"), hc.Approver)
	wantErr(t, err, errDown, "a knowledge undo over failing versions")
	storing := hooks.New(downMemory{Driver: s.Memory, puts: true}, downKnowledge{s.Knowledge}, s.Versions, hc.Now)
	_, err = storing.StoreLearned(ctx, knowledge.Tenant, hc.Document("d", "t", false), hc.Learned(""))
	wantErr(t, err, errDown, "a learned document over a failing store")
	_, err = storing.Put(ctx, memwire.Put{Key: hc.KeyOf("c")}, hc.Learned(""))
	wantErr(t, err, errDown, "a learned put over a failing store")
	keeping := hooks.New(s.Memory, s.Knowledge, downVersions{Versions: s.Versions, records: true}, hc.Now)
	_, err = keeping.Put(ctx, memwire.Put{Key: hc.KeyOf("k")}, hc.Learned(""))
	wantErr(t, err, errDown, "a learned put whose version cannot be kept")
	_, err = keeping.StoreLearned(ctx, knowledge.Tenant, hc.Document("k", "t", false), hooks.Provenance{
		Origin: hooks.OriginRun,
	})
	wantErr(t, err, hooks.ErrProvenance, "an agent's knowledge write")
}

// TestABodyTheLayerCannotKeepIsNeverStored refuses a memory body or a document the versions cannot hold, and an
// undo to a kept version that cannot be read back, before anything is stored.
func TestABodyTheLayerCannotKeepIsNeverStored(t *testing.T) {
	ctx, s := context.Background(), fakeStores()
	layer := hc.Layer(s)
	body := hc.Body("t")
	body.Fields["score"] = math.NaN()
	if _, err := layer.Put(ctx, memwire.Put{Key: hc.KeyOf("nan"), Body: body}, hc.Learned("")); err == nil {
		t.Error("a body the versions cannot hold was put")
	}
	doc := hc.Document("nan", "t", true)
	doc.Vectors = [][]float64{{math.NaN()}}
	if _, err := layer.StoreLearned(ctx, knowledge.Tenant, doc, hc.Learned("")); err == nil {
		t.Error("a document the versions cannot hold was stored")
	}
	for _, ref := range []hooks.EntryRef{hooks.MemoryRef(hc.KeyOf("bad")), docRef("bad")} {
		bad := hooks.Version{Ref: ref, Version: 1, Body: json.RawMessage(`"not an entry"`), Provenance: hc.Learned("")}
		if err := s.Versions.Record(ctx, bad); err != nil {
			t.Fatal(err)
		}
	}
	learnedPut(t, layer, "bad", 1, hooks.StateApproved)
	learnedDoc(t, layer, "bad", hooks.StateApproved)
	for _, ref := range []hooks.EntryRef{hooks.MemoryRef(hc.KeyOf("bad")), docRef("bad")} {
		if _, err := layer.Undo(ctx, ref, hc.Approver); err == nil {
			t.Errorf("the %s undo to an unreadable version passed", ref.Family)
		}
	}
}

// TestAnUndoThatLosesItsRaceIsAConflict reports an undo another writer beat to the record as ErrConflict.
func TestAnUndoThatLosesItsRaceIsAConflict(t *testing.T) {
	ctx, s := context.Background(), fakeStores()
	learnedPut(t, hc.Layer(s), "raced", 0, hooks.StateApproved)
	learnedPut(t, hc.Layer(s), "raced", 1, hooks.StateApproved)
	raced := hooks.New(downMemory{Driver: s.Memory, conflicts: true}, s.Knowledge, s.Versions, hc.Now)
	_, err := raced.Undo(ctx, hooks.MemoryRef(hc.KeyOf("raced")), hc.Approver)
	wantErr(t, err, hooks.ErrConflict, "an undo that lost its race")
}

// TestTheWrappedDriversPassEverythingElseThrough hands each call the layer does not decide straight to the driver,
// keeps a learned document stored through the wrapped driver as a version, and refuses one without its evidence.
func TestTheWrappedDriversPassEverythingElseThrough(t *testing.T) {
	ctx, s := context.Background(), fakeStores()
	layer := hc.Layer(s)
	m, k := layer.MemoryDriver(), layer.KnowledgeDriver()
	if m.Declare() != s.Memory.Declare() || k.Declare() != s.Knowledge.Declare() {
		t.Error("the wrapped drivers declare another driver")
	}
	key := hc.KeyOf("p")
	subject := memwire.Subject{Tenant: key.Tenant, SubjectKind: key.SubjectKind, SubjectDigest: key.SubjectDigest}
	_, deleteErr := m.Delete(ctx, key)
	_, subjectErr := m.DeleteSubject(ctx, subject)
	_, scanErr := m.ScanExpired(ctx, memwire.Scan{Tenant: key.Tenant, Now: hc.Now(), Limit: 1})
	_, countErr := m.Count(ctx, memwire.CountOf{Tenant: key.Tenant})
	synced, _, syncErr := k.StoreDocument(ctx, knowledge.Tenant, hc.Document("synced", "a synced page", false))
	learned := hc.Document("learned", "a learned page", false)
	learned.Learning = &kwire.Learning{
		State: hooks.StateApproved, Origin: string(hooks.OriginLearned), Lesson: hc.Lesson, ApprovedBy: hc.Approver,
		Evidence: []string{"seen twice"},
	}
	_, _, learnedErr := k.StoreDocument(ctx, knowledge.Tenant, learned)
	learned.Learning.Evidence = nil
	_, _, refusedErr := k.StoreDocument(ctx, knowledge.Tenant, learned)
	wantErr(t, refusedErr, hooks.ErrProvenance, "a learned document without its evidence")
	_, docErr := k.DeleteDocument(ctx, kwire.Scope{Tenant: knowledge.Tenant}, "synced")
	_, docSubjectErr := k.DeleteSubject(ctx, knowledge.Tenant, hc.Customer, "d")
	_, listErr := k.ListDocuments(ctx, kwire.Scope{Tenant: knowledge.Tenant})
	_, countDocsErr := k.Count(ctx, kwire.Scope{Tenant: knowledge.Tenant})
	_, meaningErr := k.SearchMeaning(ctx, hc.Words("page"))
	for _, err := range []error{
		deleteErr, subjectErr, scanErr, countErr, syncErr, learnedErr, docErr, docSubjectErr,
		listErr, countDocsErr,
	} {
		if err != nil {
			t.Errorf("a passed through call failed: %v", err)
		}
	}
	wantErr(t, meaningErr, knowledgefake.ErrNoMeaning, "a meaning search of a store without it")
	kept, _ := s.Versions.List(ctx, docRef("learned"), 0)
	if synced != 1 || len(kept) != 1 {
		t.Errorf("the synced document stored %d passages and the learned one kept %d versions", synced, len(kept))
	}
}

// TestTheRunDatabaseKeepsItsReReadsThroughTheLayer keeps the re-read methods of the run database's knowledge driver
// on the wrapped driver.
func TestTheRunDatabaseKeepsItsReReadsThroughTheLayer(t *testing.T) {
	ctx := context.Background()
	layer := hc.Layer(freshEmbedded(t))
	keeper, keeps := layer.KnowledgeDriver().(interface {
		HeldModel(ctx context.Context, tenant, set string) (string, error)
		ReReadOf(ctx context.Context, tenant, set string) (store.ReRead, bool, error)
	})
	if !keeps {
		t.Fatal("the wrapped run database driver lost its re-reads")
	}
	if _, _, err := keeper.ReReadOf(ctx, knowledge.Tenant, hc.Set); err != nil {
		t.Errorf("reading a re-read through the layer: %v", err)
	}
}

// TestTheLearnedEntriesArePagedNewestVersionFirst pages the learned entries of the run database through the layer.
func TestTheLearnedEntriesArePagedNewestVersionFirst(t *testing.T) {
	ctx := context.Background()
	layer := hc.Layer(freshEmbedded(t))
	for _, name := range []string{"a", "b", "c"} {
		learnedDoc(t, layer, name, hooks.StateApproved)
	}
	learnedDoc(t, layer, "a", hooks.StateApproved)
	first, next, err := layer.Learned(ctx, knowledge.Tenant, hc.Set, "", 2)
	if err != nil || len(first) != 2 || next == "" {
		t.Fatalf("the first page gave %+v %q %v", first, next, err)
	}
	rest, last, err := layer.Learned(ctx, knowledge.Tenant, "", next, 2)
	if err != nil || len(rest) != 1 || last != "" {
		t.Fatalf("the last page gave %+v %q %v", rest, last, err)
	}
	pageHolds(t, first, "a@2", "b@1")
	pageHolds(t, rest, "c@1")
}

// pageHolds holds a page of learned entries to its entries and versions in order.
func pageHolds(t *testing.T, page []hooks.Version, want ...string) {
	t.Helper()
	got := make([]string, 0, len(page))
	for _, v := range page {
		got = append(got, fmt.Sprintf("%s@%d", v.Ref.Entry, v.Version))
	}
	if !slices.Equal(got, want) {
		t.Errorf("the page gave %v, want %v", got, want)
	}
}
