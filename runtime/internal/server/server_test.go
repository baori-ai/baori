package server_test

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	agentName = "refund"
	orderPath = "lookups.order"
	amountKey = "amount"
	replyText = "Hello"
	trueText  = "true"
)

type instantClock struct{}

func (instantClock) Now() time.Time { return time.UnixMilli(1793714400000) }

func (instantClock) Sleep(context.Context, time.Duration) error { return nil }

// devBearer is the Authorization header the dev key travels in, as the view and baori dev send it.
const devBearer = "Bearer " + keys.DevKey

// site is a running API over the example refund plan, with the stub as its worker.
type site struct {
	t      *testing.T
	stub   *workertest.Stub
	store  store.Store
	engine *engine.Engine
	files  fstest.MapFS
	server *server.Server
	url    string
	keys   testKeys
	hub    *events.Hub
}

func newSite(t *testing.T) *site {
	t.Helper()
	return newSiteWith(t, nil)
}

// newSiteWith is newSite with its options changed first, the one place a test gives the guard routes or keys.
func newSiteWith(t *testing.T, change func(*server.Options)) *site {
	t.Helper()
	return newSiteOn(t, storetest.Open(t), change)
}

// newSiteOn is newSiteWith on the store it is given.
func newSiteOn(t *testing.T, kept store.Store, change func(*server.Options)) *site {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../../packages/contract/examples/refund"), "plan.json")
	if err != nil {
		t.Fatalf("reading the example plan: %v", err)
	}
	s := &site{
		t: t, stub: workertest.New(), store: kept,
		files: fstest.MapFS{refundFile: {Data: data}},
	}
	s.stub.On("", workertestOutput(refundOutput(true)))
	hub := events.NewHub()
	s.hub = hub
	logger := slog.New(slog.DiscardHandler)
	s.engine = engine.New(engine.Options{
		Approvers: approverstest.Shop(),
		Store:     s.store, Worker: s.stub, Hub: hub, Clock: instantClock{}, Logger: logger,
		Memory: shopMemory(), Knowledge: shopKnowledge(),
	})
	t.Cleanup(s.engine.Close)
	plans := server.NewPlans(s.files, s.engine.Check)
	if err := plans.Reload(); err != nil {
		t.Fatalf("loading plans: %v", err)
	}
	options := server.Options{
		Engine: s.engine, Store: s.store, Hub: hub, Plans: plans, Logger: logger, Entries: refundRoutes(t),
	}
	if change != nil {
		change(&options)
	}
	s.server = server.New(options)
	web := httptest.NewServer(s.server.Handler())
	t.Cleanup(web.Close)
	s.url = web.URL
	scriptRefund(s.stub)
	return s
}

func outputOf(value any) func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
	return func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		return wire.ExecuteResponse{Output: value}, nil
	}
}

func fakeOf(value any) func(wire.FakeRequest) (wire.FakeResponse, error) {
	return func(wire.FakeRequest) (wire.FakeResponse, error) { return wire.FakeResponse{Output: value}, nil }
}

func scriptRefund(stub *workertest.Stub) {
	scriptNotes(stub)
	stub.On("type", workertest.Script{Fake: fakeOf(map[string]any{"type": agentName})})
	stub.On(orderPath, workertest.Script{Execute: outputOf(map[string]any{"id": "1042", "total": 140})})
	stub.On("largeRefund", workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: map[string]any{amountKey: 140}}, nil
		},
	})
	stub.On("fourEyes", workertest.Script{
		Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) { return wire.ConditionResponse{}, nil },
	})
	stub.On(agentName, workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			shown, _ := req.Context["largeRefund"].(map[string]any)
			return wire.MapResponse{Input: map[string]any{"orderId": "1042", amountKey: shown[amountKey]}}, nil
		},
	})
	stub.On("reply", workertest.Script{Fake: fakeOf(map[string]any{"text": replyText})})
}

func ticketBody() string {
	return `{"agent":"refund","input":` + ticketInput() + `}`
}

// ticketInput is the refund input alone, as a routed address takes it.
func ticketInput() string {
	return `{"id":"1","subject":"s","body":"b","orderId":"1042","customerId":"c"}`
}

func (s *site) do(method, path, body string) (int, string) {
	s.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, s.url+path, strings.NewReader(body))
	if err != nil {
		s.t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", jsonType)
	req.Header.Set("Authorization", devBearer)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer closeBody(resp)
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		s.t.Fatalf("reading the answer: %v", err)
	}
	return resp.StatusCode, string(data)
}

func closeBody(resp *http.Response) {
	_ = resp.Body.Close()
}

func (s *site) expectStatus(method, path, body string, want int) string {
	s.t.Helper()
	status, answer := s.do(method, path, body)
	if status != want {
		s.t.Errorf("%s %s: got %d (%s), want %d", method, path, status, answer, want)
	}
	return answer
}

func field(t *testing.T, answer, name string) string {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal([]byte(answer), &decoded); err != nil {
		t.Fatalf("decoding %s: %v", answer, err)
	}
	value, _ := decoded[name].(string)
	return value
}

func (s *site) startRefund() string {
	s.t.Helper()
	answer := s.expectStatus(http.MethodPost, "/api/runs", ticketBody(), http.StatusAccepted)
	runID := field(s.t, answer, "runId")
	if runID == "" {
		s.t.Fatalf("got %s, want a run id", answer)
	}
	return runID
}

func (s *site) pendingID() string {
	s.t.Helper()
	pending, err := s.store.PendingApprovals()
	if err != nil || len(pending) != 1 {
		s.t.Fatalf("got %v, %v, want one approval", pending, err)
	}
	return pending[0].ID
}

func (s *site) status(runID string) string {
	s.t.Helper()
	run, _, err := s.store.LoadRun(runID)
	if err != nil {
		s.t.Fatalf("load: %v", err)
	}
	return run.Status
}

// engineStatus waits for the run to rest, then reads its status: the run saves it just after its last event.
func (s *site) engineStatus(runID string) string {
	s.t.Helper()
	s.engine.Wait()
	return s.status(runID)
}

func expect[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func TestTheFrontPageWithNoViewNamesTheBuild(t *testing.T) {
	s := newSite(t)
	answer := s.expectStatus(http.MethodGet, "/", "", http.StatusServiceUnavailable)
	expect(t, "names the build", strings.Contains(answer, "npm run build"), true)
}

func TestAnUnknownRouteAnswersASentenceInJSON(t *testing.T) {
	s := newSite(t)
	answer := s.expectStatus(http.MethodGet, "/nope", "", http.StatusNotFound)
	expect(t, "sentence", strings.Contains(field(t, answer, "error"), "/nope"), true)
}

func TestAgentsListsTheLoadedPlans(t *testing.T) {
	s := newSite(t)
	answer := s.expectStatus(http.MethodGet, "/api/agents", "", http.StatusOK)
	expect(t, "lists refund", strings.Contains(answer, `"agent":"refund"`), true)
}

func TestReloadPicksUpANewPlanFile(t *testing.T) {
	s := newSite(t)
	s.files["other.json"] = &fstest.MapFile{
		Data: []byte(`{"plan":1,"agent":"other","version":"1.0.0","steps":[{"id":"a","kind":"code"}]}`),
	}
	before := s.expectStatus(http.MethodGet, "/api/agents", "", http.StatusOK)
	expect(t, "before reload", strings.Contains(before, `"agent":"other"`), false)
	after := s.expectStatus(http.MethodPost, "/api/reload", "", http.StatusOK)
	expect(t, "after reload", strings.Contains(after, `"agent":"other"`), true)
}

func TestApprovalsAndOutboxAreListed(t *testing.T) {
	s := newSite(t)
	s.startRefund()
	s.engine.Wait()
	approvals := s.expectStatus(http.MethodGet, "/api/approvals", "", http.StatusOK)
	expect(t, "lists the approval", strings.Contains(approvals, s.pendingID()), true)
	outbox := s.expectStatus(http.MethodGet, "/api/outbox", "", http.StatusOK)
	expect(t, "lists the message", strings.Contains(outbox, `"channel":"email"`), true)
}

func TestAnUnknownRunIsNotFound(t *testing.T) {
	s := newSite(t)
	answer := s.expectStatus(http.MethodGet, "/api/runs/nobody", "", http.StatusNotFound)
	expect(t, "has a sentence", field(t, answer, "error") != "", true)
}

func TestReadingARunShowsItsStatusAndSteps(t *testing.T) {
	s := newSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	answer := s.expectStatus(http.MethodGet, "/api/runs/"+runID, "", http.StatusOK)
	expect(t, "status", strings.Contains(answer, `"status":"`+store.RunWaiting+`"`), true)
	expect(t, "steps", strings.Contains(answer, `"path":"type"`), true)
}

func TestAC17TheListingSaysModelsAreLiveOnlyWhenTheyAre(t *testing.T) {
	plain := newSite(t).expectStatus(http.MethodGet, "/api/agents", "", http.StatusOK)
	expect(t, "fakes says nothing of models", strings.Contains(plain, `"models"`), false)
	live := newSiteWith(t, func(o *server.Options) { o.ModelsLive = true })
	answer := live.expectStatus(http.MethodGet, "/api/agents", "", http.StatusOK)
	expect(t, "live models are reported", strings.Contains(answer, `"models":"live"`), true)
}
