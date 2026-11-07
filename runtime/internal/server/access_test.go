package server_test

import (
	"context"
	"io"
	"net/http"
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
