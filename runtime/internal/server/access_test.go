package server_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
)

const (
	otherAgent = "other"
	otherRun   = `{"agent":"other","input":{}}`
)

// fetch sends any method with a key, or none when key is empty.
func (s *site) fetch(method, path, key, body string) answer {
	s.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, s.url+path, strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", jsonType)
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer closeBody(resp)
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		s.t.Fatal(err)
	}
	return answer{status: resp.StatusCode, body: string(data), header: resp.Header}
}

func TestAC44EveryReadRouteRefusesACallWithNoValidKey(t *testing.T) {
	s, _, _ := routedSite(t)
	for _, path := range []string{
		runsPath, "/api/runs/x", "/api/runs/x/events", "/api/approvals", "/api/parked",
		"/api/outbox", "/api/agents", "/api/workers",
	} {
		for _, key := range []string{"", "not-a-key"} {
			if got := s.fetch(http.MethodGet, path, key, ""); got.status != http.StatusUnauthorized {
				t.Errorf("GET %s with %q: got %d, want 401", path, key, got.status)
			}
		}
	}
}

func TestAC5AnUnroutedAgentIsRefusedWithTheSentenceByTheDevKeyAndANamedKey(t *testing.T) {
	s, _, _ := routedSite(t)
	s.files["other.json"] = &fstest.MapFile{Data: []byte(otherPlan)}
	s.expectStatus(http.MethodPost, reloadRoute, "", http.StatusOK)
	for _, key := range []string{keys.DevKey, s.keys.ops} {
		got := s.fetch(http.MethodPost, runsPath, key, otherRun)
		if got.status != http.StatusForbidden || got.body != `{"error":"`+server.NotRouted+`"}`+"\n" {
			t.Errorf("got %d %s, want the unrouted sentence", got.status, got.body)
		}
	}
	unknown := s.fetch(http.MethodPost, runsPath, "", `{"agent":"nobody","input":{}}`)
	expect(t, "an unknown agent with no key", unknown.status, http.StatusUnauthorized)
}

func TestAC36AScheduledOnlyAgentCannotBeStartedOnDemandByAnyKey(t *testing.T) {
	s, source, _ := routedSite(t)
	s.files["other.json"] = &fstest.MapFile{Data: []byte(otherPlan)}
	s.expectStatus(http.MethodPost, reloadRoute, "", http.StatusOK)
	table := *source.Table()
	table.Routes = append(table.Routes, entries.Route{
		Kind: entries.KindSchedule, Address: "hourly UTC", Agent: otherAgent, File: "entries/agents.ts",
		Auth: entries.Auth{Kind: entries.AuthKey},
	})
	source.Set(&table)
	for _, key := range []string{keys.DevKey, s.keys.ops} {
		got := s.fetch(http.MethodPost, runsPath, key, otherRun)
		expect(t, "a scheduled-only start", got.status, http.StatusForbidden)
	}
}

func TestAC27TheRunAPITakesNoEntryOrActorField(t *testing.T) {
	s, _, _ := routedSite(t)
	for _, extra := range []string{`"entry":"http"`, `"actor":{"kind":"system"}`} {
		body := `{"agent":"refund","input":` + ticketInput() + `,` + extra + `}`
		expect(t, extra, s.fetch(http.MethodPost, runsPath, keys.DevKey, body).status, http.StatusBadRequest)
	}
}

func TestAC34ANamedKeySeesOnlyItsAgentsRunsAndCannotReload(t *testing.T) {
	s, _, _ := routedSite(t)
	s.files["other.json"] = &fstest.MapFile{Data: []byte(otherPlan)}
	s.expectStatus(http.MethodPost, reloadRoute, "", http.StatusOK)
	s.startRefund()
	s.engine.Wait()
	mine := s.fetch(http.MethodGet, "/api/runs", s.keys.refundOnly, "")
	if mine.status != http.StatusOK || !strings.Contains(mine.body, `"agent":"refund"`) {
		t.Errorf("got %d %s, want refund runs", mine.status, mine.body)
	}
	theirs := s.fetch(http.MethodGet, "/api/runs", s.keys.other, "")
	if strings.Contains(theirs.body, `"agent":"refund"`) {
		t.Errorf("a key with no refund permission saw a refund run: %s", theirs.body)
	}
	approvals := s.fetch(http.MethodGet, "/api/approvals", s.keys.other, "")
	if strings.Contains(approvals.body, `"runId"`) {
		t.Errorf("a key with no refund permission saw a refund approval: %s", approvals.body)
	}
	expect(t, "reload by a named key", s.fetch(http.MethodPost, reloadRoute, s.keys.refundOnly, "").status,
		http.StatusForbidden)
	expect(t, "workers by a named key", s.fetch(http.MethodGet, "/api/workers", s.keys.refundOnly, "").status,
		http.StatusForbidden)
}

func TestAC40AnOperatorKeyOnALiveGuardReloadsReadsAndStarts(t *testing.T) {
	s, _, _ := routedSiteIn(t, true)
	ops := s.keys.ops
	expect(t, "reload", s.fetch(http.MethodPost, reloadRoute, ops, "").status, http.StatusOK)
	expect(t, "workers", s.fetch(http.MethodGet, "/api/workers", ops, "").status, http.StatusOK)
	expect(t, "runs", s.fetch(http.MethodGet, "/api/runs", ops, "").status, http.StatusOK)
	expect(t, "start", s.fetch(http.MethodPost, runsPath, ops, ticketBody()).status, http.StatusAccepted)
	expect(t, "reload by refund:run", s.fetch(http.MethodPost, reloadRoute, s.keys.refundOnly, "").status,
		http.StatusForbidden)
	expect(t, "the dev key live", s.fetch(http.MethodGet, "/api/runs", keys.DevKey, "").status,
		http.StatusUnauthorized)
}

// fromElsewhere sends a request straight to the handler from an address that is not loopback.
func fromElsewhere(s *site, method, path, key, body string) *httptest.ResponseRecorder {
	s.t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	r.RemoteAddr = "203.0.113.9:4000"
	r.Header.Set("Content-Type", jsonType)
	r.Header.Set("Authorization", "Bearer "+key)
	w := httptest.NewRecorder()
	s.server.Handler().ServeHTTP(w, r)
	return w
}

func TestANamedKeyCannotReadOrAnswerARunOfAnotherAgent(t *testing.T) {
	s, _, _ := routedSite(t)
	runID := s.startRefund()
	s.engine.Wait()
	other := s.keys.other
	expect(t, "read", s.fetch(http.MethodGet, "/api/runs/"+runID, other, "").status, http.StatusForbidden)
	expect(t, "events", s.fetch(http.MethodGet, "/api/runs/"+runID+"/events", other, "").status, http.StatusForbidden)
	answer := approveBody
	expect(t, "answer", s.fetch(http.MethodPost, approvePath+s.pendingID(), other, answer).status, http.StatusForbidden)
	expect(t, "settle", s.fetch(http.MethodPost, "/api/parked/"+runID, other,
		`{"operationId":"x","happened":true,"by":"sara"}`).status, http.StatusForbidden)
	expect(t, "event to a run", s.fetch(http.MethodPost, eventPath, other,
		`{"name":"x","runId":"`+runID+`"}`).status, http.StatusForbidden)
	expect(t, "event to every run", s.fetch(http.MethodPost, eventPath, other, `{"name":"x"}`).status,
		http.StatusForbidden)
	outbox := s.fetch(http.MethodGet, "/api/outbox", other, "")
	expect(t, "outbox", outbox.status, http.StatusOK)
}

func TestFR45ALiveAnswerFromAnotherMachineNeedsOperator(t *testing.T) {
	s, _, _ := routedSiteIn(t, true)
	s.fetch(http.MethodPost, runsPath, s.keys.desk, ticketBody())
	s.engine.Wait()
	id := s.pendingID()
	answer := approveBody
	refused := fromElsewhere(s, http.MethodPost, approvePath+id, s.keys.desk, answer)
	expect(t, "a named key from elsewhere", refused.Code, http.StatusForbidden)
	body := `{"operationId":"x","happened":true,"by":"s"}`
	settle := fromElsewhere(s, http.MethodPost, "/api/parked/x", s.keys.desk, body)
	expect(t, "a settlement from elsewhere", settle.Code, http.StatusForbidden)
}

func TestFR48A429CarriesRetryAfterAndTheTimeComesFromTheClock(t *testing.T) {
	s, source, _ := routedSite(t)
	table := *source.Table()
	limited := table.Routes[0]
	limited.Address = "/limited"
	limited.RateLimit = &entries.RateLimit{Count: 1, Per: "day"}
	table.Routes = append(table.Routes, limited)
	source.Set(&table)
	expect(t, "first", s.call("/limited", s.keys.desk, ticketInput()).status, http.StatusAccepted)
	over := s.call("/limited", s.keys.desk, ticketInput())
	if over.status != http.StatusTooManyRequests || over.header.Get("Retry-After") == "" {
		t.Errorf("got %d %v, want 429 with Retry-After", over.status, over.header)
	}
	clocked := newSiteWith(t, func(options *server.Options) { options.Clock = instantClock{} })
	expect(t, "a clocked guard", clocked.fetch(http.MethodGet, "/api/runs", keys.DevKey, "").status, http.StatusOK)
}

func TestAC31AShippedGuardHasNoClockRoute(t *testing.T) {
	s, _, _ := routedSite(t)
	got := s.fetch(http.MethodPost, "/api/clock", keys.DevKey, `{"now":"2026-11-07T06:00:00Z"}`)
	if got.status != http.StatusNotFound || !strings.Contains(got.body, "there is no POST /api/clock") {
		t.Errorf("got %d %s, want noRoute", got.status, got.body)
	}
}

func TestFR46AnAnsweredApprovalTellsItsConflictOnlyToAKeyThatMaySeeItsRun(t *testing.T) {
	s, _, _ := routedSite(t)
	s.startRefund()
	s.engine.Wait()
	id := s.pendingID()
	answer := approveBody
	expect(t, "first answer", s.fetch(http.MethodPost, approvePath+id, s.keys.desk, answer).status, http.StatusOK)
	expect(t, "again by a key that may", s.fetch(http.MethodPost, approvePath+id, s.keys.desk, answer).status,
		http.StatusConflict)
	refused := s.fetch(http.MethodPost, approvePath+id, s.keys.other, answer)
	unseen := s.fetch(http.MethodGet, "/api/runs/"+s.runIDOf(id), s.keys.other, "")
	if refused.status != http.StatusForbidden || refused.body != unseen.body {
		t.Errorf("got %d %q, want the refusal of an unseen run, %q", refused.status, refused.body, unseen.body)
	}
}

// runIDOf is the run of an approval, read with the dev key.
func (s *site) runIDOf(approvalID string) string {
	s.t.Helper()
	approval, err := s.store.Approval(approvalID)
	if err != nil {
		s.t.Fatal(err)
	}
	return approval.RunID
}
