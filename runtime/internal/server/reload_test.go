package server_test

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	reloadRoute = "/api/reload"
	newWorker   = "http://127.0.0.1:5999"
)

// swapSite is a site whose reload hands out a second stub, so a test can see which worker a call reached.
type swapSite struct {
	*site
	second *workertest.Stub
	api    http.Handler
}

func newSwapSite(t *testing.T) *swapSite {
	t.Helper()
	data := refundBytes(t)
	s := &site{t: t, stub: workertest.New(), store: memory.New(), files: fstest.MapFS{refundFile: {Data: data}}}
	hub := events.NewHub()
	logger := slog.New(slog.DiscardHandler)
	s.engine = engine.New(engine.Options{
		Approvers: approverstest.Shop(),
		Store:     s.store, Workers: engine.NewWorkers("http://127.0.0.1:5000", s.stub), Hub: hub, Clock: instantClock{},
		Logger: logger, Memory: shopMemory(), Knowledge: shopKnowledge(),
	})
	t.Cleanup(s.engine.Close)
	plans := server.NewPlans(s.files, s.engine.Check)
	if err := plans.Reload(); err != nil {
		t.Fatalf("loading plans: %v", err)
	}
	second := workertest.New()
	keyPath, made := keysFile(t, t.TempDir())
	s.keys = made
	s.server = server.New(server.Options{
		Entries: refundRoutes(t), Engine: s.engine, Store: s.store, Hub: hub, Plans: plans, Logger: logger,
		NewWorker: func(string) engine.Worker { return second },
		Door:      &door.Door{Keys: keys.NewStore(keyPath), Limiter: door.NewLimiter()},
	})
	handler := s.server.Handler()
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	s.url = web.URL
	scriptRefund(s.stub)
	scriptRefund(second)
	return &swapSite{site: s, second: second, api: handler}
}

func swapBody(t *testing.T, address string, digests map[string]string) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{"worker": address, "digests": digests})
	if err != nil {
		t.Fatalf("encoding: %v", err)
	}
	return string(body)
}

func (s *swapSite) digests() map[string]string {
	s.t.Helper()
	digests := map[string]string{}
	for _, agent := range readAgents(s.t, s.site).Agents {
		digests[agent.Agent] = agent.Digest
	}
	return digests
}

func (s *swapSite) listWorkers() []engine.WorkerStatus {
	s.t.Helper()
	var answer struct {
		Workers []engine.WorkerStatus `json:"workers"`
	}
	text := s.expectStatus(http.MethodGet, "/api/workers", "", http.StatusOK)
	if err := json.Unmarshal([]byte(text), &answer); err != nil {
		s.t.Fatalf("decoding %s: %v", text, err)
	}
	return answer.Workers
}

func (s *swapSite) changeTitle() {
	s.t.Helper()
	changed := strings.Replace(string(refundBytes(s.t)), `"title": "Refund"`, `"title": "Refund it"`, 1)
	s.files[refundFile] = &fstest.MapFile{Data: []byte(changed)}
}

func digestOfFile(t *testing.T, files fs.FS, name string) map[string]string {
	t.Helper()
	data, err := fs.ReadFile(files, name)
	if err != nil {
		t.Fatalf("reading: %v", err)
	}
	return map[string]string{agentName: sha256Hex(data)}
}

func TestASwapWithDigestsThatDifferChangesNothing(t *testing.T) {
	s := newSwapSite(t)
	before := s.digests()
	s.changeTitle()
	answer := s.expectStatus(http.MethodPost, reloadRoute, swapBody(t, newWorker, before), http.StatusConflict)
	expect(t, "the sentence", strings.Contains(answer, "changed"), true)
	expect(t, "the digest stands", s.digests()[agentName], before[agentName])
	expect(t, "one worker", len(s.listWorkers()), 1)
}

func TestASwapToAWorkerThatIsNotLoopbackChangesNothing(t *testing.T) {
	s := newSwapSite(t)
	for _, address := range []string{"http://10.0.0.5:5999", "https://example.org", "not a url", ""} {
		answer := s.expectStatus(http.MethodPost, reloadRoute, swapBody(t, address, s.digests()), http.StatusBadRequest)
		expect(t, "the sentence", strings.Contains(answer, "loopback"), true)
	}
	expect(t, "one worker", len(s.listWorkers()), 1)
}

func TestASwapFromAnotherMachineChangesNothing(t *testing.T) {
	s := newSwapSite(t)
	body := strings.NewReader(swapBody(t, newWorker, s.digests()))
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, reloadRoute, body)
	r.Header.Set("Authorization", "Bearer "+s.keys.ops)
	r.RemoteAddr = "10.0.0.5:6000"
	r.Host = "127.0.0.1:4317"
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.api.ServeHTTP(w, r)
	expect(t, "the status", w.Code, http.StatusForbidden)
	expect(t, "one worker", len(s.listWorkers()), 1)
}

func TestAReloadWithNoBodyBehavesAsBefore(t *testing.T) {
	s := newSwapSite(t)
	s.changeTitle()
	s.expectStatus(http.MethodPost, reloadRoute, "", http.StatusOK)
	expect(t, "the new title", readAgents(t, s.site).Agents[0].Title, "Refund it")
	expect(t, "one worker", len(s.listWorkers()), 1)
}

func TestAReloadWithABodyThatIsNoSwapIsAnsweredInASentence(t *testing.T) {
	s := newSwapSite(t)
	answer := s.expectStatus(http.MethodPost, reloadRoute, `{"nope":1}`, http.StatusBadRequest)
	expect(t, "the sentence", strings.Contains(answer, "does not match"), true)
}

func TestAnAcceptedSwapChangesThePlansAndTheWorkerTogether(t *testing.T) {
	s := newSwapSite(t)
	s.changeTitle()
	body := swapBody(t, newWorker, digestOfFile(t, s.files, refundFile))
	answer := s.expectStatus(http.MethodPost, reloadRoute, body, http.StatusOK)
	expect(t, "the generation", strings.Contains(answer, `"generation":1`), true)
	expect(t, "the new title", readAgents(t, s.site).Agents[0].Title, "Refund it")
	workers := s.listWorkers()
	expect(t, "two workers", len(workers), 2)
	expect(t, "the old generation", workers[0].Generation, 0)
	expect(t, "the new generation", workers[1].Generation, 1)
	expect(t, "the new one current", workers[1].Current, true)
	expect(t, "the new address", workers[1].Address, newWorker)
}

func TestARunHeldAcrossASwapFinishesOnItsOldWorkerAndANewRunUsesTheNewOne(t *testing.T) {
	s := newSwapSite(t)
	held := s.startRefund()
	s.engine.Wait()
	id := s.pendingID()
	beforeCalls := len(s.second.Calls())
	s.expectStatus(http.MethodPost, reloadRoute, swapBody(t, newWorker, s.digests()), http.StatusOK)
	expect(t, "the old worker is held", s.listWorkers()[0].LiveRuns, 1)
	expect(t, "still waiting", s.status(held), store.RunWaiting)
	answer := fmt.Sprintf(`{"decision":"approved","by":"sara","revision":%d}`, 1)
	s.expectStatus(http.MethodPost, approvePath+id, answer, http.StatusOK)
	s.engine.Wait()
	expect(t, "the second worker saw nothing", len(s.second.Calls()), beforeCalls)
	expect(t, "the old worker is free", s.listWorkers()[0].LiveRuns, 0)
	s.startRefund()
	s.engine.Wait()
	expect(t, "the new run reached the new worker", len(s.second.Calls()) > beforeCalls, true)
}

func TestASwapRefusedForADuplicatePlanNamesTheFiles(t *testing.T) {
	s := newSwapSite(t)
	digests := s.digests()
	s.files["copy.json"] = &fstest.MapFile{Data: refundBytes(t)}
	text := s.expectStatus(http.MethodPost, reloadRoute, swapBody(t, newWorker, digests), http.StatusConflict)
	if !strings.Contains(text, "both declare the agent refund") {
		t.Errorf("got %s, want the duplicate named", text)
	}
}

func TestADotFileInThePlansFolderIsNotAPlan(t *testing.T) {
	s := newSwapSite(t)
	digests := s.digests()
	s.files[".copy.json"] = &fstest.MapFile{Data: refundBytes(t)}
	s.expectStatus(http.MethodPost, reloadRoute, swapBody(t, newWorker, digests), http.StatusOK)
}

func TestAReloadBodyOverTheLimitIsAnsweredInASentence(t *testing.T) {
	s := newSwapSite(t)
	text := s.expectStatus(http.MethodPost, reloadRoute, strings.Repeat(" ", 1<<25), http.StatusBadRequest)
	expect(t, "the sentence", strings.Contains(text, "the request body is over"), true)
}
