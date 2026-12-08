package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/signin"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

const (
	opsEnv   = "TEST_OPERATOR_KEY"
	opsKey   = "an-operator-key"
	keyEnv   = "--key-env"
	urlFlag  = "--url"
	connFlag = "--connection"
)

// heldGuard stands in for a running guard: it holds the project's store and serves the owner's sign-in routes over
// it, giving full access to the operator key only.
func heldGuard(t *testing.T, p *signInProject) *httptest.Server {
	t.Helper()
	opened, err := embedded.Open(context.Background(), p.args[1])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	table, err := connections.Load(p.args[5])
	if err != nil {
		t.Fatal(err)
	}
	s := serving{options: serveOptions{Console: guardConsole}, env: func(key string) string { return p.env[key] }}
	service, err := signInService(s, table, opened)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(service.Owner(func(r *http.Request) (string, bool) {
		return "key:ops", r.Header.Get("Authorization") == "Bearer "+opsKey
	}))
	t.Cleanup(server.Close)
	return server
}

func TestAC7AC50TheOwnersCommandsReachTheRunningGuardThatHoldsTheStore(t *testing.T) {
	p := newSignInProject(t, false)
	p.env[opsEnv] = opsKey
	guard := heldGuard(t, p)
	remote := []string{urlFlag, guard.URL + "/", keyEnv, opsEnv}
	link := p.must("link", append([]string{connFlag, calendarName, "--actor", annActor}, remote...)...)
	if !strings.HasPrefix(link["address"].(string), guardConsole+signin.StartPath+"?link=") {
		t.Fatalf("a link through the running guard, got %v", link)
	}
	state := p.must("state", append([]string{connFlag, calendarName, "--actor", annActor}, remote...)...)
	if state["state"] != signin.StateNeeds {
		t.Fatalf("got %v", state)
	}
	byAddr := []string{"--addr", strings.TrimPrefix(guard.URL, "http://"), keyEnv, opsEnv}
	if gone := p.must("withdraw", append([]string{connFlag, calendarName}, byAddr...)...); gone["withdrawn"] != 0.0 {
		t.Fatalf("a withdrawal through the guard's own address, got %v", gone)
	}
	refusals := map[string][]string{
		signin.OwnerRefused:      {verbCounts, urlFlag, guard.URL},
		"this run has no person": {"link", connFlag, calendarName, urlFlag, guard.URL, keyEnv, opsEnv},
		"stop it, then keep":     {"keep", connFlag, driveName, urlFlag, guard.URL},
		"does not answer":        {verbCounts, urlFlag, "http://127.0.0.1:1"},
		"guard store sign-in":    {verbCounts, urlFlag, "http://bad host"},
	}
	for says, args := range refusals {
		if _, err := p.run(args[0], args[1:]...); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%v gave %v, want %q", args, err, says)
		}
	}
}

func TestAnAnswerWithNoSentenceNamesTheGuardsStatus(t *testing.T) {
	p := newSignInProject(t, false)
	heldGuard(t, p)
	silent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(silent.Close)
	if _, err := p.run(verbCounts, urlFlag, silent.URL); err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("got %v", err)
	}
}
