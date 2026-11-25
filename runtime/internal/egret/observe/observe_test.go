package observe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
)

type clock struct{ now time.Time }

func (c clock) Now() time.Time                           { return c.now }
func (clock) Sleep(context.Context, time.Duration) error { return nil }

type fixedGuard struct {
	counts Counts
	err    error
}

func (g fixedGuard) Counts(context.Context) (Counts, error) { return g.counts, g.err }

func sequence() func() string {
	n := 0
	return func() string {
		n++
		return "corr" + strconv.Itoa(n)
	}
}

// guardServer stands in for the guard's API with runs, pending approvals that change between reads, and run codes.
func guardServer(t *testing.T, key string) *httptest.Server {
	t.Helper()
	var reads int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/runs":
			_, _ = w.Write([]byte(`{"runs":[{"id":"r1","agent":"refund"},{"id":"r2","agent":"refund"},{"id":"r3"}]}`))
		case "/api/approvals":
			if atomic.AddInt32(&reads, 1) == 1 {
				_, _ = w.Write([]byte(`{"approvals":[{"id":"a1","shows":{"amount":"secret"}},{"id":"a2"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"approvals":[{"id":"a2"},{"id":"a3"}]}`))
		case "/api/runs/codes":
			_, _ = w.Write([]byte(`{"codes":[{"code":"guard.blocked","runs":2,"description":"x"},{"code":"g2","runs":1}]}`))
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// @obligation AC-17
// TestRefusalsLoggedCountedAndOnHealth proves each refused document, signature, replay or action is logged with its
// reason code and a correlation id, counted by class in the observed state with the last refusal, and shown on the
// health endpoint with the last seen time, with no secret value anywhere.
func TestRefusalsLoggedCountedAndOnHealth(t *testing.T) {
	var log bytes.Buffer
	refusals := NewRefusals(clock{now: time.Unix(500, 0)}, &log, sequence())
	refusals.Refused(apply.ClassSignature, string(dsse.CodeWrongKey))
	refusals.Refused(apply.ClassReplay, egret.ErrReplay.Code)
	refusals.Refused(apply.ClassAction, egret.CodeActionOffList)
	refusals.RefusedReply(egret.ErrContractVersion)
	observer := &Observer{Guard: fixedGuard{}, Refusals: refusals}
	state := observer.Observe(context.Background(), egret.ObservedState{Health: egret.HealthOK}, time.Unix(450, 0))
	want := egret.Refusals{Document: 1, Signature: 1, Action: 1, Replay: 1}
	last := state.LastRefusal
	if state.Refusals != want || last.Code != "contract-version" || last.CorrelationID != "corr4" {
		t.Fatalf("the refusals were not counted with the last refusal: %+v %+v", state.Refusals, last)
	}
	logged := log.String()
	if !strings.Contains(logged, "code=wrong-key correlation=corr1") ||
		!strings.Contains(logged, "code=action-off-list correlation=corr3") {
		t.Fatalf("the log did not carry each code and correlation id: %s", logged)
	}
	healthShows(t, observer, want, &log)
	refusals.RefusedReply(errors.New("plain"))
	if counts, _ := refusals.Read(); counts.Document != 2 {
		t.Fatalf("an unnamed reply refusal was not a document refusal")
	}
	if counts, last := NewRefusals(clock{}, &log, nil).Read(); last != nil || counts != (egret.Refusals{}) {
		t.Fatalf("a fresh recorder was not empty")
	}
	if len(randomID()) != 16 {
		t.Fatalf("the random correlation id is not 16 hex characters")
	}
}

func healthShows(t *testing.T, observer *Observer, want egret.Refusals, log *bytes.Buffer) {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/health", http.NoBody)
	observer.ServeHTTP(recorder, request)
	var body HealthBody
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("the health endpoint did not answer JSON: %v", err)
	}
	if body.LastSeen != 450 || body.Refusals != want || body.Health != egret.HealthOK || body.LastRefusal == nil {
		t.Fatalf("the health endpoint did not show last seen and refusals: %+v", body)
	}
	text := log.String() + recorder.Body.String()
	if strings.Contains(text, "secret") || strings.Contains(text, "BEGIN") {
		t.Fatalf("a secret value reached the log or the health endpoint: %s", text)
	}
}

// @obligation AC-18
// TestObservedStateFromGuard proves the observed state carries runs, approvals asked, approvals answered and guard
// blocks read from the guard's own API as numbers alone, with the applied versions, and that it decodes with no extra
// field and matches the observed-state.json schema when the schema is present.
func TestObservedStateFromGuard(t *testing.T) {
	server := guardServer(t, "k")
	guard := &GuardAPI{Base: server.URL, Key: "k"}
	observer := &Observer{
		Guard: guard, Refusals: NewRefusals(clock{}, &bytes.Buffer{}, nil),
		Current: func() egret.DesiredState { return egret.DesiredState{ConfigVersion: "c2", PolicyVersion: "p1"} },
	}
	base := egret.ObservedState{Environment: "production", Release: "r1", Health: egret.HealthOK, At: 9}
	first := observer.Observe(context.Background(), base, time.Time{})
	second := observer.Observe(context.Background(), base, time.Time{})
	if first.Runs != 3 || first.GuardBlocks != 3 || first.ApprovalsAsked != 2 || first.ApprovalsAnswered != 0 {
		t.Fatalf("the first observed state did not carry the guard's numbers: %+v", first)
	}
	if second.ApprovalsAsked != 3 || second.ApprovalsAnswered != 1 || second.ConfigVersion != "c2" {
		t.Fatalf("an answered approval was not counted: %+v", second)
	}
	raw, _ := json.Marshal(second)
	if _, err := egret.ReadObserved(raw); err != nil || strings.Contains(string(raw), "secret") {
		t.Fatalf("the observed state is not numbers and codes alone: %s %v", raw, err)
	}
	matchesSchema(t, raw)
}

// matchesSchema checks every field against observed-state.json when workstream C's schema is in the tree: each key is a
// schema property and each required property is present.
func matchesSchema(t *testing.T, raw []byte) {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "packages", "contract", "schema", "protocol", "observed-state.json")
	data, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil {
		t.Logf("observed-state.json is not in the tree yet: %v", err)
		return
	}
	var schema struct {
		Properties map[string]any `json:"properties"`
		Required   []string       `json:"required"`
	}
	var fields map[string]any
	if json.Unmarshal(data, &schema) != nil || json.Unmarshal(raw, &fields) != nil {
		t.Fatalf("the schema or the state did not read")
	}
	for key := range fields {
		if _, ok := schema.Properties[key]; !ok {
			t.Fatalf("the observed state carries %q, which observed-state.json does not name", key)
		}
	}
	for _, key := range schema.Required {
		if _, ok := fields[key]; !ok {
			t.Fatalf("the observed state lacks the required %q", key)
		}
	}
}

// @obligation AC-107
// TestObservedCarriesRefusalReason proves that after a refused document and then a failed sync the next observed state
// carries the last refusal's reason class and correlation id with counts matching the log, and a guard that does not
// answer is told apart by its failure code, so a stalled sync reads apart from a refused one.
func TestObservedCarriesRefusalReason(t *testing.T) {
	var log bytes.Buffer
	refusals := NewRefusals(clock{now: time.Unix(700, 0)}, &log, sequence())
	refusals.Refused(apply.ClassSignature, string(dsse.CodeWrongKey))
	refusals.Refused(apply.ClassSignature, string(dsse.CodeWrongKey))
	observer := &Observer{Guard: fixedGuard{err: errors.New("down")}, Refusals: refusals}
	stalled := observer.Observe(context.Background(), egret.ObservedState{Health: egret.HealthStale}, time.Unix(600, 0))
	if stalled.LastRefusal == nil || stalled.LastRefusal.Code != string(dsse.CodeWrongKey) {
		t.Fatalf("the last refusal did not carry its reason: %+v", stalled.LastRefusal)
	}
	if !strings.Contains(log.String(), "correlation="+stalled.LastRefusal.CorrelationID) {
		t.Fatalf("the correlation id does not match the log")
	}
	if stalled.Refusals.Signature != strings.Count(log.String(), "class=signature") {
		t.Fatalf("the refusal counts do not match the log")
	}
	if stalled.Failure != FailureGuard || stalled.LastSeen != 600 || stalled.LastRefusal.At != 700 {
		t.Fatalf("a stalled sync did not read apart from a refused one: %+v", stalled)
	}
}

// TestGuardAPIRefusesABadAnswer proves a guard answer that is not 200, not JSON, or unreachable is an error.
func TestGuardAPIRefusesABadAnswer(t *testing.T) {
	server := guardServer(t, "k")
	if _, err := (&GuardAPI{Base: server.URL, Key: "wrong"}).Counts(context.Background()); err == nil {
		t.Fatalf("a refused guard answer was read")
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("x"))
	}))
	defer bad.Close()
	if _, err := (&GuardAPI{Base: bad.URL, Client: bad.Client()}).Counts(context.Background()); err == nil {
		t.Fatalf("a guard answer that is not JSON was read")
	}
	if _, err := (&GuardAPI{Base: "http://127.0.0.1:1"}).Counts(context.Background()); err == nil {
		t.Fatalf("an unreachable guard was read")
	}
	if _, err := (&GuardAPI{Base: "http://bad host"}).Counts(context.Background()); err == nil {
		t.Fatalf("a bad guard address was read")
	}
}

// @obligation AC-48
// TestJWSRefusedSyncCountsUnderSignature proves a sync an Egret that accepts DSSE alone refused with jws-refused is
// counted under Signature as the last refusal, so the observed state shows why the connector stopped syncing.
func TestJWSRefusedSyncCountsUnderSignature(t *testing.T) {
	var log bytes.Buffer
	refusals := NewRefusals(clock{now: time.Unix(500, 0)}, &log, sequence())
	refusals.RefusedReply(egret.Refusal{Code: string(dsse.CodeJWSRefused)})
	counts, last := refusals.Read()
	if counts.Signature != 1 || last == nil || last.Code != string(dsse.CodeJWSRefused) {
		t.Fatalf("got %+v %+v, want the jws-refused sync counted under signature", counts, last)
	}
}
