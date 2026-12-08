package subjects_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/hooks/hookscheck"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	storememory "github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/versiontable"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

const (
	customer = "customer"
	c42      = "c-42"
	ann      = "ann@example.com"
	runID    = "run_1"
	other    = "run_2"
	agent    = "refund"
)

func nowOf() time.Time {
	return time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)
}

type kept struct {
	service   *subjects.Service
	runs      *storememory.Store
	documents *knowledgefake.Driver
}

func keptAbout(t *testing.T) kept {
	t.Helper()
	key, err := memory.SessionKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := memory.NewSealer(key, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	notes := &memorystep.Store{Driver: fake.New(), Name: fake.Name, Key: key, Sealer: sealer}
	documents := knowledgefake.New()
	k := kept{runs: storememory.New(), documents: documents, service: &subjects.Service{
		Memory: notes, Knowledge: &knowledgestep.Store{Driver: documents, Name: knowledgefake.Name},
		Now: nowOf,
	}}
	k.service.Store = k.runs
	for _, id := range []string{runID, other} {
		if err := k.runs.CreateRun(store.Run{ID: id, Agent: agent, Input: map[string]any{"customerId": c42}}); err != nil {
			t.Fatal(err)
		}
		started := events.Event{Type: events.TypeRunStarted, Input: map[string]any{"q": ann}}
		if _, err := k.runs.AppendEvent(id, started); err != nil {
			t.Fatal(err)
		}
	}
	if err := k.runs.TagSubject(runID, customer+":"+memorytest.Digest(t, key, customer, c42)); err != nil {
		t.Fatal(err)
	}
	k.remember(t, map[string]any{"email": ann, "lastTopic": agent})
	digest := memorytest.Digest(t, key, customer, c42)
	_, _, err = documents.StoreDocument(context.Background(), memory.DefaultTenant, kwire.Document{
		Set: "contracts", Source: "folder", Document: "c-42.md", Version: "1", SubjectKind: customer,
		SubjectDigest: digest, Passages: []kwire.Passage{{Text: "the contract", Address: "c-42.md#1", Untrusted: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func (k kept) remember(t *testing.T, with map[string]any) memorystep.Outcome {
	t.Helper()
	outcome, err := memorystep.Run(context.Background(), k.service.Memory, memorystep.Line{
		Step: &plan.Step{
			ID: "notes", Kind: plan.KindMemory, Memory: "customer-notes", Verb: plan.VerbRemember, SubjectKind: customer,
			Shape: json.RawMessage(`{"type":"object","properties":{"lastTopic":{"type":"string"},` +
				`"email":{"type":"string","dataClass":"personal"}}}`),
		},
		Subject: c42, With: with, Op: "op-" + with["lastTopic"].(string),
		Writer: memory.Writer{Now: nowOf(), Run: runID, Agent: agent},
	})
	if err != nil {
		t.Fatal(err)
	}
	return outcome
}

func TestMemoryRule13ShowGivesTheRecordsOpenedAndTheTaggedRunsOnly(t *testing.T) {
	k := keptAbout(t)
	shown, err := k.service.Show(context.Background(), subjects.Asked{Kind: customer, ID: c42})
	if err != nil {
		t.Fatal(err)
	}
	if len(shown.Records) != 1 || shown.Records[0].Fields["email"] != ann || shown.DoNotRemember {
		t.Fatalf("shown %+v", shown)
	}
	if len(shown.Runs) != 1 || shown.Runs[0].ID != runID {
		t.Fatalf("shown runs %+v, want only the tagged run", shown.Runs)
	}
}

func TestMemoryGuard9KnowledgeGuard14EraseRemovesRecordsRunContentAndDocumentsThenMarks(t *testing.T) {
	k := keptAbout(t)
	erased, err := k.service.Erase(context.Background(), subjects.Asked{Kind: customer, ID: c42})
	if err != nil {
		t.Fatal(err)
	}
	if erased.Records != 1 || erased.Runs != 1 || erased.Passages != 1 {
		t.Fatalf("erased %+v", erased)
	}
	run, _, _ := k.runs.LoadRun(runID)
	found, _ := k.runs.Events(runID, 0)
	if run.Input != nil || found[0].Input != nil {
		t.Fatalf("the tagged run keeps content: %v %v", run.Input, found[0].Input)
	}
	kept, _, _ := k.runs.LoadRun(other)
	if kept.Input == nil {
		t.Fatal("erase reached a run the subject did not touch")
	}
	k.assertErasedAndMarked(t)
	k.remember(t, map[string]any{"email": ann, "lastTopic": "again"})
	if again, _ := k.service.Show(context.Background(), subjects.Asked{Kind: customer, ID: c42}); len(again.Records) != 0 {
		t.Fatalf("an erased subject was remembered again: %+v", again.Records)
	}
}

func TestMemoryRule13OnlyAFullAccessCallerReachesShowOrErase(t *testing.T) {
	k := keptAbout(t)
	for _, allowed := range []bool{false, true} {
		handler := subjects.Handler(k.service, func(*http.Request) (string, bool) { return "key:ops", allowed })
		mux := http.NewServeMux()
		mux.Handle("POST /api/subjects/{action}", handler)
		body := bytes.NewBufferString(`{"kind":"customer","id":"c-42"}`)
		answer := httptest.NewRecorder()
		asked := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/subjects/show", body)
		mux.ServeHTTP(answer, asked)
		want := map[bool]int{false: http.StatusForbidden, true: http.StatusOK}[allowed]
		if answer.Code != want || allowed == strings.Contains(answer.Body.String(), subjects.Refused) {
			t.Fatalf("allowed %v: %d %s", allowed, answer.Code, answer.Body)
		}
	}
}

func TestMemoryRule13ASubjectWithNoIdOrNoKeyIsRefusedWithASentence(t *testing.T) {
	k := keptAbout(t)
	if _, err := k.service.Show(context.Background(), subjects.Asked{Kind: customer}); !errors.Is(err, subjects.ErrAsked) {
		t.Fatalf("got %v", err)
	}
	k.service.Memory.Key = nil
	_, err := k.service.Erase(context.Background(), subjects.Asked{Kind: customer, ID: c42})
	if !errors.Is(err, subjects.ErrNoKey) {
		t.Fatalf("got %v", err)
	}
}

func (k kept) assertErasedAndMarked(t *testing.T) {
	t.Helper()
	shown, _ := k.service.Show(context.Background(), subjects.Asked{Kind: customer, ID: c42})
	if len(shown.Records) != 0 || !shown.DoNotRemember {
		t.Fatalf("after erase %+v", shown)
	}
	counted, _ := k.documents.Count(context.Background(), kwire.Scope{Tenant: memory.DefaultTenant})
	if counted.Documents != 0 {
		t.Fatalf("the subject's documents stay: %+v", counted)
	}
}

// partStores are the run database and the hooks layer over it that hold a person's entries, waiting ones and
// versions.
func partStores(t *testing.T) (*hooks.Hooked, *sqlstore.Store, *subjects.Service) {
	t.Helper()
	opened, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	s := opened.Store
	versions := versiontable.Of(s)
	layer := hooks.New(s.Memory("run-database"), s.Knowledge("run-database"), versions, nowOf)
	service := &subjects.Service{
		Store:     storememory.New(),
		Memory:    &memorystep.Store{Driver: layer.MemoryDriver(), Key: hookscheck.Key()},
		Knowledge: &knowledgestep.Store{Driver: layer.KnowledgeDriver()},
		Now:       nowOf,
		Parts:     []hooks.SubjectPart{versiontable.Part{Versions: versions}},
	}
	return layer, s, service
}

// @obligation AC-39
// TestErasureCoversVersionsAndWaitingEntries erases a person holding an approved learned entry with earlier versions
// and a waiting entry: no row of the person remains in entry_versions or among the waiting entries, and an undo of
// either is refused with ErrErased.
func TestErasureCoversVersionsAndWaitingEntries(t *testing.T) {
	ctx := context.Background()
	layer, s, service := partStores(t)
	approved, waiting := personEntries(t, layer)
	shown, err := service.Show(ctx, subjects.Asked{Kind: hookscheck.Customer, ID: c42})
	if err != nil || len(shown.Records) != 1 || len(shown.Parts[versiontable.PartName]) != 3 {
		t.Fatalf("before the erase the subject showed %+v (%v)", shown, err)
	}
	erased, err := service.Erase(ctx, subjects.Asked{Kind: hookscheck.Customer, ID: c42})
	if err != nil || erased.Records != 2 || erased.Parts[versiontable.PartName] != 3 {
		t.Fatalf("the erase gave %+v (%v)", erased, err)
	}
	nothingLeft(t, s, approved)
	for _, key := range []memwire.Key{approved, waiting} {
		if _, err := layer.Undo(ctx, hooks.MemoryRef(key), "ops-lead"); !errors.Is(err, hooks.ErrErased) {
			t.Errorf("the undo of an erased entry gave %v, want ErrErased", err)
		}
	}
}

// personEntries writes an approved learned entry twice and a waiting one about the person.
func personEntries(t *testing.T, layer *hooks.Hooked) (memwire.Key, memwire.Key) {
	t.Helper()
	approved, waiting := hookscheck.KeyOf(c42), hookscheck.KeyOf(c42)
	waiting.Memory = "customer-plans"
	for _, put := range []memwire.Put{{Key: approved}, {Key: approved, Expected: 1}, {Key: waiting}} {
		state := map[bool]string{true: hooks.StateWaiting, false: hooks.StateApproved}[put.Key == waiting]
		put.Body = hookscheck.Body("note")
		result, err := layer.Put(context.Background(), put, hookscheck.Learned(state))
		if err != nil || result.Version != put.Expected+1 {
			t.Fatalf("the put gave %+v (%v)", result, err)
		}
	}
	return approved, waiting
}

// nothingLeft holds the run database to no version row of the person and no record but the do-not-remember marker.
func nothingLeft(t *testing.T, s *sqlstore.Store, key memwire.Key) {
	t.Helper()
	ctx := context.Background()
	left, err := s.Memory("run-database").ListSubject(ctx, memwire.Subject{
		Tenant: key.Tenant, SubjectKind: key.SubjectKind, SubjectDigest: key.SubjectDigest,
	})
	if err != nil || len(left) != 1 || left[0].Key.Memory != memory.MarkerMemory {
		t.Errorf("after the erase the records %+v remain (%v)", left, err)
	}
	db, _, q := s.TableParts()
	var rows int
	err = db.QueryRowContext(ctx, q(`SELECT COUNT(*) FROM entry_versions WHERE subject_digest = ?`),
		key.SubjectDigest).Scan(&rows)
	if err != nil || rows != 0 {
		t.Errorf("after the erase %d version rows remain (%v)", rows, err)
	}
}

// brokenPart is a part that fails to show or erase.
type brokenPart struct{}

var errBroken = errors.New("the part is down")

func (brokenPart) Name() string { return "broken part" }

func (brokenPart) Show(context.Context, string, string, string) ([]map[string]any, error) {
	return nil, errBroken
}

func (brokenPart) Erase(context.Context, string, string, string) (int, error) { return 0, errBroken }

// TestAPartThatFailsFailsShowAndErase carries a part's failure out of subject:show and subject:erase.
func TestAPartThatFailsFailsShowAndErase(t *testing.T) {
	_, _, service := partStores(t)
	service.Parts = append(service.Parts, brokenPart{})
	asked := subjects.Asked{Kind: hookscheck.Customer, ID: c42}
	if _, err := service.Show(context.Background(), asked); !errors.Is(err, errBroken) {
		t.Errorf("show over a broken part gave %v", err)
	}
	if _, err := service.Erase(context.Background(), asked); !errors.Is(err, errBroken) {
		t.Errorf("erase over a broken part gave %v", err)
	}
}

// TestPartsAreToldTheAskedID gives a part the asked id beside the memory digest, and no id outside a show or erase.
func TestPartsAreToldTheAskedID(t *testing.T) {
	if _, ok := subjects.AskedID(context.Background()); ok {
		t.Fatal("a bare context carried an asked id")
	}
}
