package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/erase"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/shadow"
	"github.com/baori-ai/baori/runtime/internal/store"
	storememory "github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// The person the wired subject erase names, the one who must stay, and the guard key that holds operator.
const (
	anaEmail  = "ana@example.test"
	bobEmail  = "bob@example.test"
	anaRun    = "run_ana"
	bobRun    = "run_bob"
	guardKey  = "op-key"
	emailKind = "email"
	anAgent   = "refund"
)

// moduleStore is a store a module registers with the subject erase, known to nothing else (AC-69).
type moduleStore struct{ rows map[string]int }

func (*moduleStore) Name() string { return "momo lessons" }

func (m *moduleStore) Show(context.Context, string, string, string) ([]map[string]any, error) {
	return nil, nil
}

func (m *moduleStore) Erase(_ context.Context, _, kind, digest string) (int, error) {
	removed := m.rows[kind+":"+digest]
	delete(m.rows, kind+":"+digest)
	return removed, nil
}

// guardSide is a guard's subject registry: the real subjects service over a memory store, a run store and a knowledge
// store, the server stores the guard registers at start (run logs and shadow answers) and a module's own store,
// served on the guard's subject route to a caller with the operator key.
type guardSide struct {
	url, logs, answers string
	module             *moduleStore
	digest             string
}

func newGuardSide(t *testing.T) guardSide {
	t.Helper()
	g := guardSide{logs: t.TempDir(), answers: t.TempDir()}
	service := seededService(t, &g)
	named := phasehwire.RegisterServerStores(func(name string) string {
		return map[string]string{"BAORI_RUN_LOG_DIR": g.logs, shadow.DirSetting: g.answers}[name]
	})
	g.module = &moduleStore{rows: map[string]int{emailKind + ":" + g.digest: 3}}
	subjects.Register(g.module)
	t.Cleanup(func() {
		for _, name := range append(named, g.module.Name()) {
			subjects.Unregister(name)
		}
	})
	caller := func(r *http.Request) (string, bool) {
		return "key:ops", r.Header.Get("Authorization") == "Bearer "+guardKey
	}
	mux := http.NewServeMux()
	mux.Handle("POST /api/subjects/{action}", subjects.Handler(service, caller))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	g.url = server.URL
	seedServerFiles(t, g)
	return g
}

// seededService is the subjects service holding ana in a memory record, a tagged run and a knowledge document.
func seededService(t *testing.T, g *guardSide) *subjects.Service {
	t.Helper()
	key, err := memory.SessionKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	g.digest = memorytest.Digest(t, key, emailKind, anaEmail)
	notes := &memorystep.Store{Driver: fake.New(), Name: fake.Name, Key: key}
	documents := knowledgefake.New()
	runs := storememory.New()
	for _, id := range []string{anaRun, bobRun} {
		if err := runs.CreateRun(store.Run{ID: id, Agent: anAgent, Input: map[string]any{"q": id}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := runs.TagSubject(anaRun, emailKind+":"+g.digest); err != nil {
		t.Fatal(err)
	}
	_, err = memorystep.Run(context.Background(), notes, memorystep.Line{
		Step: &plan.Step{
			ID: "notes", Kind: plan.KindMemory, Memory: "customer-notes", Verb: plan.VerbRemember, SubjectKind: emailKind,
			Shape: json.RawMessage(`{"type":"object","properties":{"lastTopic":{"type":"string"}}}`),
		},
		Subject: anaEmail, With: map[string]any{"lastTopic": anAgent}, Op: "op-1",
		Writer: memory.Writer{Now: testNow(), Run: anaRun, Agent: anAgent},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = documents.StoreDocument(context.Background(), memory.DefaultTenant, kwire.Document{
		Set: "contracts", Source: "folder", Document: "ana.md", Version: "1", SubjectKind: emailKind,
		SubjectDigest: g.digest, Passages: []kwire.Passage{{Text: "the contract", Address: "ana.md#1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &subjects.Service{
		Store: runs, Memory: notes, Knowledge: &knowledgestep.Store{Driver: documents, Name: knowledgefake.Name},
		Now: testNow,
	}
}

// seedServerFiles writes a run log and a shadow answer for ana's run and for bob's, bob's naming the environment
// production and a count of 1, so a short id could never reach them.
func seedServerFiles(t *testing.T, g guardSide) {
	t.Helper()
	for dir, files := range map[string]map[string]string{
		g.logs: {
			"staging/1_" + anaRun + ".json": `{"run_id":"` + anaRun + `","environment":"staging","steps":[]}`,
			"staging/2_" + bobRun + ".json": `{"run_id":"` + bobRun + `","environment":"production","n":"1"}`,
		},
		g.answers: {
			"a.json": `{"run":"` + anaRun + `","input":{"email":"` + anaEmail + `"}}`,
			"b.json": `{"run":"` + bobRun + `","input":{"email":"` + bobEmail + `"}}`,
		},
	} {
		for name, body := range files {
			path := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// subjectRig is the connector wired for real, pointed at the guard side, with a people document naming ana and bob.
func subjectRig(t *testing.T, g guardSide, key string) *roadRig {
	t.Helper()
	one, two := newSigningKey(t), newSigningKey(t)
	first := signed(t, policyWith(1, "", one, two), one)
	c := wireChainWith(t, first, map[string]string{
		feedSetting: filepath.Join(t.TempDir(), "feed.json"), countsSetting: filepath.Join(t.TempDir(), "counts.json"),
		eraseSaltSetting: "fake-erase-salt", runLogSetting: g.logs, backupHoldSetting: "35",
		"BAORI_GUARD_URL": g.url, guardKeySetting: key,
	}, &egret.MemoryStore{})
	if err := c.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatalf("the first policy was not installed: %v", err)
	}
	people := filepath.Join(c.dir, "people")
	if err := os.MkdirAll(people, 0o700); err != nil {
		t.Fatal(err)
	}
	doc := `{"project":"p","environment":"staging","people":["` + anaEmail + `","` + bobEmail + `"],"payload":"eA=="}`
	if err := os.WriteFile(filepath.Join(people, strings.Repeat("a", 64)+".json"), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	return &roadRig{wiredChain: c, first: first, one: one, two: two}
}

// subjectBundle is a signed subject erase of ana on staging.
func subjectBundle(t *testing.T, r *roadRig, nonce string) []byte {
	t.Helper()
	payload, _ := json.Marshal(map[string]any{
		"schema_version": "1.1.0", "doc_type": "baori.erase-request", "application": policyProject(t, r.first),
		"environment": stagingEnv, "policy_digest": r.first.Digest, docNonce: nonce,
		"issued_at": testNow().Format(time.RFC3339), "scope": erase.ScopeSubject,
		"subject": map[string]string{"kind": emailKind, "id": anaEmail},
	})
	return eraseBundleOf(t, r, payload)
}

// @obligation AC-62 AC-69 AC-107 PI-14 PI-15
// TestAC62ASignedSubjectEraseReachesEveryRegisteredStoreThroughTheWiredRoad sends a signed subject erase to the real
// connector road, which reaches the real subject registry on the guard: ana's memory record, run, knowledge passage,
// run log, shadow answer, a module's registered store and her address in the people document are gone, bob's run
// log, shadow answer and address stay, and the receipt lists every part with its count, the backups still holding
// her, and never her address.
func TestAC62ASignedSubjectEraseReachesEveryRegisteredStoreThroughTheWiredRoad(t *testing.T) {
	g := newGuardSide(t)
	r := subjectRig(t, g, guardKey)
	got := r.call(t, http.MethodPost, "/_baori/v1/environments/"+stagingEnv+"/erase", dsse.BundleMediaType,
		subjectBundle(t, r, "nonce-subject-wired-aaaaaa"))
	var body struct {
		Receipt contract.EraseReceipt `json:"receipt"`
	}
	if got.status != http.StatusCreated || json.Unmarshal([]byte(got.body), &body) != nil ||
		strings.Contains(got.body, anaEmail) || !strings.Contains(got.body, `"where":"backup"`) {
		t.Fatalf("the erase answered %d %s", got.status, got.body)
	}
	counts := map[string]int64{}
	for _, part := range body.Receipt.Parts {
		if part.Failed != 0 {
			t.Fatalf("the part %s failed: %s", part.Part, got.body)
		}
		counts[string(part.Part)] = part.Erased
	}
	want := map[string]int64{
		"memory_records": 1, "runs": 1, "knowledge_passages": 1, "run_logs": 1, "shadow_answers": 1,
		"momo_lessons": 3, "people_documents": 1,
	}
	for name, n := range want {
		if counts[name] != n {
			t.Fatalf("the receipt lists %s=%d, want %d: %s", name, counts[name], n, got.body)
		}
	}
	keptOnlyBob(t, g, r)
}

// keptOnlyBob checks ana's files are gone and bob's stay.
func keptOnlyBob(t *testing.T, g guardSide, r *roadRig) {
	t.Helper()
	gone := []string{filepath.Join(g.logs, "staging", "1_"+anaRun+".json"), filepath.Join(g.answers, "a.json")}
	kept := []string{filepath.Join(g.logs, "staging", "2_"+bobRun+".json"), filepath.Join(g.answers, "b.json")}
	for _, path := range gone {
		if _, err := os.Stat(path); err == nil {
			t.Fatalf("%s still holds ana", path)
		}
	}
	for _, path := range kept {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%s, bob's, was removed: %v", path, err)
		}
	}
	doc, _ := os.ReadFile(filepath.Join(r.dir, "people", strings.Repeat("a", 64)+".json"))
	if strings.Contains(string(doc), anaEmail) || !strings.Contains(string(doc), bobEmail) || len(g.module.rows) != 0 {
		t.Fatalf("the people document is %s and the module keeps %v", doc, g.module.rows)
	}
}

// @obligation AC-62 PI-14
// TestAC62AGuardThatRefusesTheKeyIsListedAsFailed: a connector whose guard key does not hold operator gets a receipt
// that lists the guard's stores as failed with the next step, and nothing on the guard is erased.
func TestAC62AGuardThatRefusesTheKeyIsListedAsFailed(t *testing.T) {
	g := newGuardSide(t)
	r := subjectRig(t, g, "read-key")
	got := r.call(t, http.MethodPost, "/_baori/v1/environments/"+stagingEnv+"/erase", dsse.BundleMediaType,
		subjectBundle(t, r, "nonce-subject-wired-bbbbbb"))
	var body struct {
		Receipt contract.EraseReceipt `json:"receipt"`
	}
	if got.status != http.StatusCreated || json.Unmarshal([]byte(got.body), &body) != nil ||
		body.Receipt.Parts[0].Part != erase.SubjectsPart || body.Receipt.Parts[0].Failed != 1 ||
		body.Receipt.Parts[0].NextStep == nil || len(g.module.rows) != 1 {
		t.Fatalf("a refused guard key answered %d %s", got.status, got.body)
	}
	if _, err := os.Stat(filepath.Join(g.logs, "staging", "1_"+anaRun+".json")); err != nil {
		t.Fatalf("a refused guard erased ana's run log: %v", err)
	}
}
