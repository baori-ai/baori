package syncs_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const policiesName = "policies"

const triageAgent = "triage"

const usd = "USD"

const folder = "knowledge/policies"

func service(logs *bytes.Buffer) *syncs.Service {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	set := &plan.Step{
		ID: policiesName, Kind: plan.KindKnowledge, Set: policiesName, Verb: plan.VerbSearch, DataClass: "internal",
		Sources: []plan.KnowledgeSource{{Kind: plan.SourceFolder, Location: folder}},
	}
	return &syncs.Service{
		Driver: fake.New(),
		Folders: fstest.MapFS{folder + "/returns.md": &fstest.MapFile{
			Data: []byte("# Returns\n\nWorn shoes come back within 30 days.\n"), ModTime: at,
		}},
		Sets:  func(name string) (*plan.Step, bool) { return set, name == policiesName },
		Audit: slog.New(slog.NewJSONHandler(logs, nil)),
	}
}

func post(t *testing.T, h http.Handler, step, body string) (int, map[string]any) {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(
		context.Background(), http.MethodPost, "/api/knowledge/sync/"+step, strings.NewReader(body),
	)
	r.SetPathValue("step", step)
	h.ServeHTTP(w, r)
	var answer map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &answer)
	return w.Code, answer
}

func TestAC5AC56APlanGivesTheReportAndAOneTimeTokenAndTheApplyIsAuditedWithCountsOnly(t *testing.T) {
	var logs bytes.Buffer
	h := syncs.Handler(service(&logs), func(*http.Request) bool { return true })
	code, planned := post(t, h, "plan", `{"set":"policies"}`)
	token, _ := planned["token"].(string)
	if code != http.StatusOK || !strings.HasPrefix(token, "sync_") || planned["report"] == nil {
		t.Fatalf("plan answered %d %v", code, planned)
	}
	if code, applied := post(t, h, "apply", `{"set":"policies","token":"`+token+`"}`); code != http.StatusOK ||
		applied["applied"] == nil {
		t.Fatalf("apply answered %d %v", code, applied)
	}
	if code, _ := post(t, h, "apply", `{"set":"policies","token":"`+token+`"}`); code != http.StatusConflict {
		t.Fatalf("a used token answered %d", code)
	}
	if !strings.Contains(logs.String(), syncs.AuditMessage) || strings.Contains(logs.String(), "Worn shoes") ||
		strings.Contains(logs.String(), "returns.md") {
		t.Fatalf("the audit line is %s", logs.String())
	}
}

func TestAC29AC46OnlyAnOperatorSyncsAKnownSetAndOneSyncOfASetRunsAtATime(t *testing.T) {
	var logs bytes.Buffer
	s := service(&logs)
	if code, _ := post(t, syncs.Handler(s, func(*http.Request) bool { return false }), "plan",
		`{"set":"policies"}`); code != http.StatusForbidden {
		t.Fatalf("a caller without full access answered %d", code)
	}
	h := syncs.Handler(s, func(*http.Request) bool { return true })
	for body, want := range map[string]int{`{"set":"other"}`: http.StatusNotFound, `{}`: http.StatusBadRequest} {
		if code, _ := post(t, h, "plan", body); code != want {
			t.Fatalf("%s answered %d, want %d", body, code, want)
		}
	}
	if code, _ := post(t, h, "rewind", `{"set":"policies"}`); code != http.StatusNotFound {
		t.Fatalf("an unknown step answered %d", code)
	}
	block := make(chan struct{})
	started := make(chan struct{})
	s.Sources = func(*plan.Step) []knowledge.Reader {
		close(started)
		<-block
		return nil
	}
	go func() { _, _ = s.Plan(t.Context(), policiesName) }()
	<-started
	code, _ := post(t, h, "plan", `{"set":"policies"}`)
	close(block)
	if code != http.StatusConflict {
		t.Fatalf("a second sync of a running set answered %d", code)
	}
	s.Skipped(t.Context(), policiesName)
	if !strings.Contains(logs.String(), knowledge.OutcomeSkipped) {
		t.Fatalf("the skipped sync was not recorded: %s", logs.String())
	}
}
