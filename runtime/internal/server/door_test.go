package server_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/keys"
)

// answer is one reply of the guard with the headers a door refusal sets.
type answer struct {
	status int
	body   string
	header http.Header
}

// call posts to the guard with a key, or with none when key is empty.
func (s *site) call(path, key, body string) answer {
	s.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, s.url+path, strings.NewReader(body))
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

func TestAC2ACallWithNoKeyIsRefusedWithWWWAuthenticateAndStartsNoRun(t *testing.T) {
	s, _, _ := routedSite(t)
	got := s.call("/support/refunds", "", ticketInput())
	if got.status != http.StatusUnauthorized || got.header.Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("got %d %v, want 401 with Bearer", got.status, got.header)
	}
	runs, err := s.store.Runs("")
	if err != nil || len(runs) != 0 {
		t.Errorf("got %d runs, %v, want none", len(runs), err)
	}
}

func TestAC3AKeyedCallAnswers202AndTheRunCompletesWithTheKeyAsActor(t *testing.T) {
	s, _, _ := routedSite(t)
	got := s.call("/support/refunds/", s.keys.desk, ticketInput())
	if got.status != http.StatusAccepted {
		t.Fatalf("got %d %s, want 202", got.status, got.body)
	}
	runID := field(t, got.body, "runId")
	s.engine.Wait()
	run, _, err := s.store.LoadRun(runID)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, "actor", run.Actor.Name, "desk")
	expect(t, "entry", run.Entry, "http /support/refunds")
	if strings.Contains(got.body, s.keys.desk) {
		t.Error("the answer holds the key")
	}
}

func TestAC19AWrongKeyAndAnInsufficientKeyAreRefusedWithoutSayingWhy(t *testing.T) {
	s, _, _ := routedSite(t)
	wrong := s.call("/support/refunds", "not-a-key", ticketInput())
	none := s.call("/support/refunds", "", ticketInput())
	if wrong.status != http.StatusUnauthorized || wrong.body != none.body {
		t.Errorf("got %d %q and %q, want one 401 body", wrong.status, wrong.body, none.body)
	}
	short := s.call("/support/refunds", s.keys.other, ticketInput())
	if short.status != http.StatusForbidden || strings.Contains(short.body, "refund:run") {
		t.Errorf("got %d %s, want a 403 naming no permission", short.status, short.body)
	}
	dev := s.call("/support/refunds", keys.DevKey, ticketInput())
	expect(t, "dev key on fakes", dev.status, http.StatusAccepted)
}

func TestAnUnroutedPathStillAnswersNoRoute(t *testing.T) {
	s, _, _ := routedSite(t)
	got := s.call("/refunds", s.keys.desk, ticketInput())
	if got.status != http.StatusNotFound || !strings.Contains(got.body, "there is no POST /refunds") {
		t.Errorf("got %d %s, want noRoute", got.status, got.body)
	}
	s.expectStatus(http.MethodGet, "/support/refunds", "", http.StatusNotFound)
}

func TestFR29TheBearerSchemeIsReadWithoutRegardToCase(t *testing.T) {
	s, _, _ := routedSite(t)
	for _, scheme := range []string{"bearer", "BEARER", "Bearer"} {
		got := s.fetchWith(http.MethodGet, "/api/runs", scheme+" "+keys.DevKey)
		expect(t, scheme, got, http.StatusOK)
	}
	expect(t, "another scheme", s.fetchWith(http.MethodGet, "/api/runs", "Basic "+keys.DevKey), http.StatusUnauthorized)
}

// fetchWith sends a raw Authorization header and gives the status.
func (s *site) fetchWith(method, path, authorization string) int {
	s.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, s.url+path, http.NoBody)
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Authorization", authorization)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	closeBody(resp)
	return resp.StatusCode
}
