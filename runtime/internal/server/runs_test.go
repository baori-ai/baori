package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	approvePath = "/api/approvals/"
	declineBody = `{"decision":"declined","by":"sara","revision":1}`
	approveBody = `{"decision":"approved","by":"sara","revision":1}`
	answerBody  = `{"decision":"approved","by":"sara","revision":1,"change":{"amount":120}}`
)

// @obligation AC-21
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
	s.expectStatus(http.MethodPost, approvePath+s.pendingID(), declineBody, http.StatusOK)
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
		{"no name", `{"decision":"approved","revision":1}`, http.StatusBadRequest},
		{"no revision", `{"decision":"approved","by":"s"}`, http.StatusBadRequest},
		{"a revision that is not a number", `{"decision":"approved","by":"s","revision":"1"}`, http.StatusBadRequest},
		{"an unchangeable field", `{"decision":"approved","by":"s","revision":1,"change":{"id":"9"}}`, http.StatusBadRequest},
		{"a slot that does not exist", `{"decision":"approved","by":"s","revision":1,"slot":"no"}`, http.StatusBadRequest},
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

// @obligation AC-25
func TestARaiseOverTheAPIIsRefusedWithASentence(t *testing.T) {
	s := newSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	body := `{"decision":"approved","by":"sara","revision":1,"change":{"amount":1200}}`
	answer := s.expectStatus(http.MethodPost, approvePath+s.pendingID(), body, http.StatusBadRequest)
	expect(t, "sentence", strings.Contains(field(t, answer, "error"), "between zero"), true)
	expect(t, "status", s.status(runID), store.RunWaiting)
}

func TestABelowZeroChangeOverTheAPIIsRefusedWithASentence(t *testing.T) {
	s := newSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	body := `{"decision":"approved","by":"sara","revision":1,"change":{"amount":-5000}}`
	answer := s.expectStatus(http.MethodPost, approvePath+s.pendingID(), body, http.StatusBadRequest)
	expect(t, "sentence", strings.Contains(field(t, answer, "error"), "between zero"), true)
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
		{"refused plan", `{"agent":"looping","input":{}}`, http.StatusUnprocessableEntity, "asks for 2 approvals"},
		{"plan that does not decode", `{"agent":"broken","input":{}}`, http.StatusUnprocessableEntity, "plan version"},
		{"input outside the schema", `{"agent":"refund","input":{}}`, http.StatusBadRequest, "required field"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSite(t)
			s.files["looping.json"] = &fstest.MapFile{Data: []byte(`{"plan":1,"agent":"looping","version":"1.0.0",` +
				`"steps":[{"id":"ask","kind":"approval","approvers":["a"],"count":2,"via":{"email":true}}]}`)}
			s.files["broken.json"] = &fstest.MapFile{Data: []byte(`{"plan":9}`)}
			s.expectStatus(http.MethodPost, "/api/reload", "", http.StatusOK)
			answer := s.expectStatus(http.MethodPost, "/api/runs", tc.body, tc.want)
			expect(t, "sentence", strings.Contains(field(t, answer, "error"), tc.text), true)
			runs, _ := s.store.Runs("")
			expect(t, "runs", len(runs), 0)
		})
	}
}

// @obligation AC-24
func TestOversizedUnknownAndMalformedBodiesAreRefusedEverywhere(t *testing.T) {
	huge := `{"pad":"` + strings.Repeat("x", 2<<20) + `"}`
	bodies := map[string]string{
		"over the limit": huge, "unknown field": `{"nope":1}`, "malformed": `{"by":`, "two values": `{} {}`,
	}
	paths := []string{runsPath, approvePath + "any", "/api/parked/any", "/api/events"}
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

func eventRequest(t *testing.T, key, remote, body string, headers map[string]string) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, eventPath, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+key)
	r.RemoteAddr, r.Host = remote, loopHost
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
			s, _, _ := routedSite(t)
			w := httptest.NewRecorder()
			s.server.Handler().ServeHTTP(w, eventRequest(t, s.keys.ops, tc.remote, `{"name":"x"}`, tc.headers))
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

// @obligation AC-17
func TestAParkedRunIsListedAndSettledOnceOverTheAPI(t *testing.T) {
	cases := []struct {
		name     string
		happened string
		status   string
	}{
		{"it happened", trueText, store.RunCompleted},
		{"it did not", "false", store.RunFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSite(t)
			runID := parkRefund(s)
			sends := len(s.stub.CallsTo(workertest.EndpointExecute, agentName))
			before := s.expectStatus(http.MethodGet, "/api/parked", "", http.StatusOK)
			expect(t, "listed before", strings.Contains(before, runID), true)
			body := `{"operationId":"` + s.parkedOperation(runID) + `","happened":` + tc.happened + settledRefund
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
	s.expectStatus(http.MethodPost, approvePath+s.pendingID(), approveBody, http.StatusOK)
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

const twoApproversPlan = `{"plan":1,"agent":"two","version":"1.0.0","steps":[` +
	`{"id":"ask","kind":"approval","approvers":["lead","finance"],"count":2,"via":{"email":true},` +
	`"canChange":["amount"],"binds":"pay"},` +
	`{"id":"pay","kind":"tool","tool":"pay","access":"write","approval":"ask"}]}`

// startTwoApprovers runs a write that needs two people and maps it from what they settled on.
func (s *site) startTwoApprovers() string {
	s.t.Helper()
	s.stub.On("ask", workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: map[string]any{amountKey: 140}}, nil
		},
	})
	s.stub.On("pay", workertest.Script{
		Map: func(req wire.MapRequest) (wire.MapResponse, error) {
			shown, _ := req.Context["ask"].(map[string]any)
			return wire.MapResponse{Input: map[string]any{amountKey: shown[amountKey]}}, nil
		},
	})
	s.files["two.json"] = &fstest.MapFile{Data: []byte(twoApproversPlan)}
	s.expectStatus(http.MethodPost, "/api/reload", "", http.StatusOK)
	answer := s.expectStatus(http.MethodPost, "/api/runs", `{"agent":"two","input":{}}`, http.StatusAccepted)
	s.engine.Wait()
	return field(s.t, answer, "runId")
}

// listedRevision reads the revision the way a person's page does, from GET /api/approvals.
func (s *site) listedRevision() int {
	s.t.Helper()
	var listed struct {
		Approvals []struct {
			Revision int `json:"revision"`
		} `json:"approvals"`
	}
	body := s.expectStatus(http.MethodGet, "/api/approvals", "", http.StatusOK)
	if err := json.Unmarshal([]byte(body), &listed); err != nil || len(listed.Approvals) != 1 {
		s.t.Fatalf("got %s, %v, want one approval", body, err)
	}
	return listed.Approvals[0].Revision
}

func answeredAt(by string, revision int, rest string) string {
	return fmt.Sprintf(`{"decision":"approved","by":%q,"revision":%d%s}`, by, revision, rest)
}

// @obligation AC-33
func TestAnAnswerFromBeforeAChangeGetsAConflictAndRecordsNothing(t *testing.T) {
	s := newSite(t)
	runID := s.startTwoApprovers()
	id := s.pendingID()
	first := s.listedRevision()
	s.expectStatus(http.MethodPost, approvePath+id, answeredAt("ann", first, ""), http.StatusOK)
	expect(t, "an approval changes no value", s.listedRevision(), first)
	s.expectStatus(http.MethodPost, approvePath+id, answeredAt("bo", first, `,"change":{"amount":90}`), http.StatusOK)
	second := s.listedRevision()
	if second == first {
		t.Fatalf("the revision stayed %d through a change", first)
	}
	before, _ := s.store.PendingApprovals()
	eventsBefore, _ := s.store.Events(runID, 0)
	answer := s.expectStatus(http.MethodPost, approvePath+id, answeredAt("ann", first, ""), http.StatusConflict)
	expect(t, "sentence", strings.Contains(field(t, answer, "error"), "changed"), true)
	s.expectStatus(http.MethodPost, approvePath+id, `{"decision":"approved","by":"ann"}`, http.StatusBadRequest)
	s.engine.Wait()
	after, _ := s.store.PendingApprovals()
	eventsAfter, _ := s.store.Events(runID, 0)
	expect(t, "answers recorded", len(after[0].Answers), len(before[0].Answers))
	expect(t, "events", len(eventsAfter), len(eventsBefore)+1)
	expect(t, "the refusal is recorded", eventsAfter[len(eventsAfter)-1].Value["reason"], "replaced")
	expect(t, "status", s.status(runID), store.RunWaiting)
	expect(t, "sends", len(s.stub.CallsTo(workertest.EndpointExecute, "pay")), 0)
	s.expectStatus(http.MethodPost, approvePath+id, answeredAt("ann", second, ""), http.StatusOK)
	s.engine.Wait()
	expect(t, "status after approving what is there", s.status(runID), store.RunCompleted)
	calls := s.stub.CallsTo(workertest.EndpointExecute, "pay")
	if len(calls) != 1 || !strings.Contains(string(calls[0].Raw), `"amount":90`) {
		t.Errorf("got %+v, want amount 90 sent once", calls)
	}
}

func TestASecondApproverAnsweringAnOldPageGetsAConflict(t *testing.T) {
	s := newSite(t)
	runID := s.startTwoApprovers()
	id := s.pendingID()
	seen := s.listedRevision()
	s.expectStatus(http.MethodPost, approvePath+id, answeredAt("ann", seen, `,"change":{"amount":90}`), http.StatusOK)
	s.expectStatus(http.MethodPost, approvePath+id, answeredAt("bo", seen, ""), http.StatusConflict)
	expect(t, "status", s.status(runID), store.RunWaiting)
	expect(t, "sends", len(s.stub.CallsTo(workertest.EndpointExecute, "pay")), 0)
}

// notesKept is the agent's notes as the guard kept them, or the failure it was told to give.
type notesKept struct {
	text map[string]string
	err  error
}

func (n *notesKept) KeepNotes(_ context.Context, runID, text string) error {
	if n.err != nil {
		return n.err
	}
	n.text[runID] = text
	return nil
}

func TestAC11TheAgentKeepsItsNotesOnlyForARunItMayReach(t *testing.T) {
	expectStatusOf := func(s *site, path, body string, want int) {
		t.Helper()
		s.expectStatus(http.MethodPut, path, body, want)
	}
	plain := newSite(t)
	runID := plain.startRefund()
	plain.engine.Wait()
	expectStatusOf(plain, "/api/runs/"+runID+"/notes", "x", http.StatusNotFound)
	kept := &notesKept{text: map[string]string{}}
	s := newSiteWith(t, func(o *server.Options) { o.Notes = kept })
	runID = s.startRefund()
	s.engine.Wait()
	expectStatusOf(s, "/api/runs/"+runID+"/notes", "# Notes\nfound two orders", http.StatusNoContent)
	expect(t, "notes", kept.text[runID], "# Notes\nfound two orders")
	expectStatusOf(s, "/api/runs/run_none/notes", "x", http.StatusNotFound)
	expectStatusOf(s, "/api/runs/"+runID+"/notes", strings.Repeat("x", 1<<20+1), http.StatusRequestEntityTooLarge)
	kept.err = fmt.Errorf("the folder is gone")
	expectStatusOf(s, "/api/runs/"+runID+"/notes", "x", http.StatusInternalServerError)
}
