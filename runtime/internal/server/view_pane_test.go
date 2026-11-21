package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/server"
)

const egretApp = "https://app.egret.example"

// @obligation AC-33
func TestPaneFramingCookiesAndOrigin(t *testing.T) {
	gate := newGate()
	s := newConsoleSite(t, gated(gate), func(o *server.Options) { o.View, o.PaneOrigin = viewFiles(), egretApp })
	pane := s.send(http.MethodGet, server.PanePath, nil)
	closeBody(pane)
	if policy := pane.Header.Get("Content-Security-Policy"); !strings.HasSuffix(policy, "frame-ancestors "+egretApp) ||
		pane.Header.Get("X-Frame-Options") != "" {
		t.Fatalf("the pane may be framed by %q", policy)
	}
	for _, path := range []string{"/", server.StepUpPath, server.StepUpDone} {
		full := s.send(http.MethodGet, path, nil)
		closeBody(full)
		if !strings.Contains(full.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") ||
			full.Header.Get("X-Frame-Options") != "DENY" {
			t.Fatalf("the full page %s may be framed", path)
		}
	}
	session := s.signIn()
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, s.url+"/api/subjects/erase",
		strings.NewReader(`{}`))
	request.Host = consoleHost
	request.Header.Set(originHeader, egretApp)
	request.Header.Set(contentType, jsonType)
	request.AddCookie(session)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	closeBody(response)
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("a state-changing call from Egret's origin got %d", response.StatusCode)
	}
}

// @obligation AC-36
func TestStepUpPromptRestatesTheBoundAction(t *testing.T) {
	gate := newGate()
	s := newConsoleSite(t, gated(gate), func(o *server.Options) { o.View = viewFiles() })
	session := s.signIn()
	challenge, err := gate.Challenge(context.Background(), sarasPerson, stepup.Action{
		Kind: stepup.KindSecret, Target: "STRIPE_KEY",
	})
	if err != nil {
		t.Fatal(err)
	}
	shown := s.send(http.MethodGet, "/console/step-up/challenge/"+challenge.ID, nil, session)
	defer closeBody(shown)
	var said map[string]any
	_ = json.NewDecoder(shown.Body).Decode(&said)
	if shown.StatusCode != http.StatusOK || said["kind"] != "secret" || said["target"] != "STRIPE_KEY" ||
		said["start"] != console.StartPath+"?challenge="+challenge.ID {
		t.Fatalf("the prompt reads %d %v", shown.StatusCode, said)
	}
	other := s.send(http.MethodGet, "/console/step-up/challenge/"+challenge.ID, nil)
	closeBody(other)
	if other.StatusCode != http.StatusNotFound {
		t.Fatalf("the challenge was shown to nobody signed in: %d", other.StatusCode)
	}
}
