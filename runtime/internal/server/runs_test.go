package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	approvePath = "/api/approvals/"
	answerBody  = `{"decision":"approved","by":"sara","change":{"amount":120}}`
)

func TestARunStartsAtOnceAndAnAnswerOverTheAPIFinishesIt(t *testing.T) {
	s := newSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	expect(t, "status at the approval", s.status(runID), store.RunWaiting)
	s.expectStatus(http.MethodPost, approvePath+s.pendingID(), answerBody, http.StatusOK)
	s.engine.Wait()
	expect(t, "final status", s.status(runID), store.RunCompleted)
	calls := s.stub.CallsTo(workertest.EndpointExecute, agentName)
	if len(calls) != 1 || !strings.Contains(string(calls[0].Raw), `"amount":120`) {
		t.Errorf("got %+v, want amount 120 sent", calls)
	}
}

func TestADeclineOverTheAPIStopsTheRun(t *testing.T) {
	s := newSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	s.expectStatus(http.MethodPost, approvePath+s.pendingID(), `{"decision":"declined","by":"sara"}`, http.StatusOK)
	s.engine.Wait()
	expect(t, "status", s.status(runID), store.RunStopped)
	expect(t, "refund sends", len(s.stub.CallsTo(workertest.EndpointExecute, agentName)), 0)
	expect(t, "manual sends", len(s.stub.CallsTo(workertest.EndpointExecute, "refund.manualRefund")), 0)
}

func TestASecondAnswerOverTheAPIIsRefused(t *testing.T) {
	s := newSite(t)
	s.startRefund()
	s.engine.Wait()
	id := s.pendingID()
	s.expectStatus(http.MethodPost, approvePath+id, answerBody, http.StatusOK)
	s.engine.Wait()
	answer := s.expectStatus(http.MethodPost, approvePath+id, answerBody, http.StatusConflict)
	expect(t, "sentence", strings.Contains(field(t, answer, "error"), "already answered"), true)
}

func TestAnswersThatMakeNoSenseAreRefused(t *testing.T) {
	cases := []struct {
		name string
		body string
		want int
	}{
		{"no decision", `{"by":"sara"}`, http.StatusBadRequest},
		{"no name", `{"decision":"approved"}`, http.StatusBadRequest},
		{"a field that may not change", `{"decision":"approved","by":"s","change":{"orderId":"9"}}`, http.StatusBadRequest},
		{"a slot that does not exist", `{"decision":"approved","by":"s","slot":"nobody"}`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSite(t)
			s.startRefund()
			s.engine.Wait()
			s.expectStatus(http.MethodPost, approvePath+s.pendingID(), tc.body, tc.want)
		})
	}
}

func TestARaiseOverTheAPIIsRefusedWithASentence(t *testing.T) {
	s := newSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	body := `{"decision":"approved","by":"sara","change":{"amount":1200}}`
	answer := s.expectStatus(http.MethodPost, approvePath+s.pendingID(), body, http.StatusBadRequest)
	expect(t, "sentence", strings.Contains(field(t, answer, "error"), "not raised to 1200"), true)
	expect(t, "status", s.status(runID), store.RunWaiting)
}

func TestAnsweringAnUnknownApprovalIsNotFound(t *testing.T) {
	s := newSite(t)
	s.expectStatus(http.MethodPost, approvePath+"nobody", answerBody, http.StatusNotFound)
}

func TestARunThatCannotStartIsRefusedAndCreatesNothing(t *testing.T) {
	cases := []struct {
		name string
		body string
		want int
		text string
	}{
		{"unknown agent", `{"agent":"nobody","input":{}}`, http.StatusNotFound, "no plan is loaded"},
		{"refused plan", `{"agent":"looping","input":{}}`, http.StatusUnprocessableEntity, "step loop is a each step"},
		{"plan that does not decode", `{"agent":"broken","input":{}}`, http.StatusUnprocessableEntity, "plan version"},
		{"input outside the schema", `{"agent":"refund","input":{}}`, http.StatusBadRequest, "required field"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSite(t)
			s.files["looping.json"] = &fstest.MapFile{Data: []byte(`{"plan":1,"agent":"looping","version":"1.0.0",` +
				`"steps":[{"id":"loop","kind":"each","steps":[{"id":"a","kind":"code"}]}]}`)}
			s.files["broken.json"] = &fstest.MapFile{Data: []byte(`{"plan":9}`)}
			s.expectStatus(http.MethodPost, "/api/reload", "", http.StatusOK)
			answer := s.expectStatus(http.MethodPost, "/api/runs", tc.body, tc.want)
			expect(t, "sentence", strings.Contains(field(t, answer, "error"), tc.text), true)
			runs, _ := s.store.Runs("")
			expect(t, "runs", len(runs), 0)
		})
	}
}

func TestOversizedUnknownAndMalformedBodiesAreRefusedEverywhere(t *testing.T) {
	huge := `{"pad":"` + strings.Repeat("x", 2<<20) + `"}`
	bodies := map[string]string{
		"over the limit": huge, "unknown field": `{"nope":1}`, "malformed": `{"by":`, "two values": `{} {}`,
	}
	paths := []string{"/api/runs", approvePath + "any", "/api/parked/any", "/api/events"}
	for name, body := range bodies {
		for _, path := range paths {
			t.Run(name+" on "+path, func(t *testing.T) {
				s := newSite(t)
				s.expectStatus(http.MethodPost, path, body, http.StatusBadRequest)
				runs, _ := s.store.Runs("")
				expect(t, "runs", len(runs), 0)
			})
		}
	}
}

const eventPath = "/api/events"

func eventRequest(t *testing.T, remote, body string, headers map[string]string) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, eventPath, strings.NewReader(body))
	r.RemoteAddr = remote
	r.Host = loopHost
	r.Header.Set("Content-Type", jsonType)
	for name, value := range headers {
		r.Header.Set(name, value)
	}
	return r
}

func TestOutsideEventsAreAcceptedFromThisMachineOnly(t *testing.T) {
	cases := []struct {
		name    string
		remote  string
		headers map[string]string
		want    int
	}{
		{"ipv4 loopback", "127.0.0.1:5000", nil, http.StatusOK},
		{"ipv6 loopback", "[::1]:5000", nil, http.StatusOK},
		{"another machine", "10.0.0.5:5000", nil, http.StatusForbidden},
		{"another machine claiming loopback", "10.0.0.5:5000", map[string]string{
			"X-Forwarded-For": "127.0.0.1", "Host": "localhost",
		}, http.StatusForbidden},
		{"an address that cannot be read", "somewhere", nil, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSite(t)
			w := httptest.NewRecorder()
			s.server.Handler().ServeHTTP(w, eventRequest(t, tc.remote, `{"name":"x"}`, tc.headers))
			expect(t, "status", w.Code, tc.want)
		})
	}
}

func TestADeliveredEventOverTheAPIResumesTheRunOnce(t *testing.T) {
	s := newSite(t)
	s.files["waiting.json"] = &fstest.MapFile{Data: []byte(`{"plan":1,"agent":"waiting","version":"1.0.0","steps":[` +
		`{"id":"reply","kind":"waitFor","event":"customer-replied","within":"2d","otherwise":{"action":"stop"}}]}`)}
	s.expectStatus(http.MethodPost, "/api/reload", "", http.StatusOK)
	answer := s.expectStatus(http.MethodPost, "/api/runs", `{"agent":"waiting","input":{}}`, http.StatusAccepted)
	runID := field(t, answer, "runId")
	s.engine.Wait()
	first := s.expectStatus(http.MethodPost, eventPath, `{"name":"customer-replied","payload":{"a":1}}`, http.StatusOK)
	expect(t, "first delivery", strings.Contains(first, `"delivered":1`), true)
	s.engine.Wait()
	expect(t, "status", s.status(runID), store.RunCompleted)
	second := s.expectStatus(http.MethodPost, eventPath, `{"name":"customer-replied"}`, http.StatusOK)
	expect(t, "second delivery", strings.Contains(second, `"delivered":0`), true)
	s.expectStatus(http.MethodPost, eventPath, `{}`, http.StatusBadRequest)
}

func TestAParkedRunIsListedAndSettledOnceOverTheAPI(t *testing.T) {
	cases := []struct {
		name     string
		happened string
		status   string
	}{
		{"it happened", "true", store.RunCompleted},
		{"it did not", "false", store.RunFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSite(t)
			runID := parkRefund(s)
			sends := len(s.stub.CallsTo(workertest.EndpointExecute, agentName))
			before := s.expectStatus(http.MethodGet, "/api/parked", "", http.StatusOK)
			expect(t, "listed before", strings.Contains(before, runID), true)
			body := `{"operationId":"` + s.parkedOperation(runID) + `","happened":` + tc.happened + `,"by":"sara"}`
			s.expectStatus(http.MethodPost, "/api/parked/"+runID, body, http.StatusOK)
			s.engine.Wait()
			expect(t, "status", s.status(runID), tc.status)
			expect(t, "no second send", len(s.stub.CallsTo(workertest.EndpointExecute, agentName)), sends)
			after := s.expectStatus(http.MethodGet, "/api/parked", "", http.StatusOK)
			expect(t, "listed after", strings.Contains(after, runID), false)
			s.expectStatus(http.MethodPost, "/api/parked/"+runID, body, http.StatusConflict)
		})
	}
}

func (s *site) parkedOperation(runID string) string {
	s.t.Helper()
	ops, err := s.store.Unresolved(runID)
	if err != nil || len(ops) == 0 {
		s.t.Fatalf("got %v, %v, want an unknown write", ops, err)
	}
	return ops[0].ID
}

const twoWritesPlan = `{"plan":1,"agent":"two","version":"1.0.0","steps":[{"id":"g","kind":"parallel","steps":[` +
	`{"id":"a","kind":"tool","tool":"write-a","access":"write"},` +
	`{"id":"b","kind":"tool","tool":"write-b","access":"write"}]}]}`

func TestTheSameSettlementPostedTwiceGetsAConflictAndTheOtherWriteStaysUnknown(t *testing.T) {
	s := newSite(t)
	unknown := workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, wire.ErrNoAnswer
		},
	}
	s.stub.On("g.a", unknown)
	s.stub.On("g.b", unknown)
	s.files["two.json"] = &fstest.MapFile{Data: []byte(twoWritesPlan)}
	s.expectStatus(http.MethodPost, "/api/reload", "", http.StatusOK)
	answer := s.expectStatus(http.MethodPost, "/api/runs", `{"agent":"two","input":{}}`, http.StatusAccepted)
	runID := field(t, answer, "runId")
	s.engine.Wait()
	first := s.parkedOperation(runID)
	body := `{"operationId":"` + first + `","happened":true,"by":"sara"}`
	s.expectStatus(http.MethodPost, "/api/parked/"+runID, body, http.StatusOK)
	s.engine.Wait()
	s.expectStatus(http.MethodPost, "/api/parked/"+runID, body, http.StatusConflict)
	expect(t, "status", s.status(runID), store.RunParked)
	left, _ := s.store.Unresolved(runID)
	if len(left) != 1 || left[0].ID == first || left[0].Status != store.OpUnknown {
		t.Errorf("got %+v, want the other write still unknown", left)
	}
}

func parkRefund(s *site) string {
	s.t.Helper()
	s.stub.On(agentName, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: map[string]any{"orderId": "1042", amountKey: 140}}, nil
		},
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, wire.ErrNoAnswer
		},
	})
	runID := s.startRefund()
	s.engine.Wait()
	s.expectStatus(http.MethodPost, approvePath+s.pendingID(), `{"decision":"approved","by":"sara"}`, http.StatusOK)
	s.engine.Wait()
	expect(s.t, "status", s.status(runID), store.RunParked)
	return runID
}

func TestSettlingNeedsAnAnswerAndAName(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"no operation", `{"happened":true,"by":"sara"}`},
		{"no answer", `{"operationId":"op","by":"sara"}`},
		{"no name", `{"operationId":"op","happened":true}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSite(t)
			s.expectStatus(http.MethodPost, "/api/parked/any", tc.body, http.StatusBadRequest)
		})
	}
}

func TestSettlingAnUnknownRunIsNotFound(t *testing.T) {
	s := newSite(t)
	body := `{"operationId":"op","happened":true,"by":"s"}`
	s.expectStatus(http.MethodPost, "/api/parked/nobody", body, http.StatusNotFound)
}
