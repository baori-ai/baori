package server_test

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	markedPeople = `{"format":1,"people":{"sara":{"roles":["support-lead"],"channels":{},` +
		`"users":{"shop":"00u-sara"},"operator":true}}}`
	unmarkedPeople = `{"format":1,"people":{"sara":{"roles":["support-lead"],"channels":{},` +
		`"users":{"shop":"00u-sara"}}}}`
	sarasOperator = "user:shop#00u-sara"
	pausePath     = "/api/controls/pause"
	freshSignIn   = `"signIn":"/console/sign-in/start?fresh=1"`
)

// operatorSite is a console site serving the controls, with approvers.json written as given.
func operatorSite(t *testing.T, people string) *consoleSite {
	t.Helper()
	s := newConsoleSite(t, func(o *server.Options) {
		made, err := controls.New(o.Store, instantClock{})
		if err != nil {
			t.Fatal(err)
		}
		o.Controls = made
	})
	if err := os.WriteFile(s.people, []byte(people), 0o600); err != nil {
		t.Fatal(err)
	}
	return s
}

// press posts an operator button from the console itself under a session, and gives the status and the body.
func (s *consoleSite) press(session *http.Cookie, path, body string, extra http.Header) (int, string) {
	s.t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, s.url+path,
		strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	request.Host = consoleHost
	request.Header.Set(originHeader, consoleOrigin)
	request.Header.Set(contentType, jsonType)
	for name, values := range extra {
		request.Header[name] = values
	}
	request.AddCookie(session)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		s.t.Fatal(err)
	}
	defer closeBody(response)
	data, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(data)
}

// signedInAt signs in with the issuer saying the person signed in at the time given.
func (s *consoleSite) signedInAt(at time.Time) *http.Cookie {
	s.t.Helper()
	s.idp.authTime = at
	return s.signIn()
}

func (s *consoleSite) controlAction() string {
	s.t.Helper()
	held, err := s.store.Control()
	if err != nil {
		s.t.Fatal(err)
	}
	return held.Action
}

// @obligation SD-04
func TestAC14OperatorMarkGrantsControlsOnlyInsideTheWindow(t *testing.T) {
	claimed := http.Header{"X-Baori-Operator": {"true"}}
	cases := []struct {
		name   string
		people string
		ago    time.Duration
		body   string
		extra  http.Header
		want   int
		action string
	}{
		{"marked inside the window", markedPeople, time.Minute, `{}`, nil, http.StatusOK, store.ControlPause},
		{"marked outside the window", markedPeople, time.Hour, `{}`, nil, http.StatusForbidden, store.ControlNone},
		{"no mark", unmarkedPeople, time.Minute, `{}`, nil, http.StatusForbidden, store.ControlNone},
		{
			"a mark only the client claims", unmarkedPeople, time.Minute, `{"operator":true}`, claimed,
			http.StatusForbidden, store.ControlNone,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := operatorSite(t, c.people)
			session := s.signedInAt(time.Now().Add(-c.ago))
			got, body := s.press(session, pausePath, c.body, c.extra)
			if got != c.want || s.controlAction() != c.action {
				t.Errorf("got %d %s with %q in force, want %d with %q", got, body, s.controlAction(), c.want, c.action)
			}
		})
	}
}

func TestAC14TypedOperatorKeyPathStillAppliesAControl(t *testing.T) {
	s := operatorSite(t, unmarkedPeople)
	s.expectStatus(http.MethodPost, pausePath, `{}`, http.StatusOK)
	if got := s.controlAction(); got != store.ControlPause {
		t.Errorf("got %q, want pause applied by the key path", got)
	}
}

func TestAC15StaleSignInIsSentToFreshSignIn(t *testing.T) {
	s := operatorSite(t, markedPeople)
	stale := s.signedInAt(time.Now().Add(-time.Hour))
	got, body := s.press(stale, pausePath, `{}`, nil)
	if got != http.StatusForbidden || !strings.Contains(body, freshSignIn) || !strings.Contains(body, "Sign in again") {
		t.Fatalf("got %d %s, want 403 with the fresh sign-in address", got, body)
	}
	if again, _ := s.press(stale, pausePath, `{}`, nil); again != http.StatusForbidden {
		t.Errorf("a second press on a stale sign-in got %d, want 403", again)
	}
	if action := s.controlAction(); action != store.ControlNone {
		t.Fatalf("a stale press applied %q, want nothing", action)
	}
	page := "/console/controls"
	s.idp.authTime = time.Now()
	started := s.send(http.MethodGet, console.StartPath+"?fresh=1&return="+url.QueryEscape(page), nil)
	closeBody(started)
	location, _ := url.Parse(started.Header.Get("Location"))
	s.idp.nonce = location.Query().Get("nonce")
	landed := s.send(http.MethodGet, console.CallbackPath+"?code=c&state="+location.Query().Get("state"), nil,
		started.Cookies()...)
	closeBody(landed)
	if want := page + "?" + console.ReconfirmedWord + "=" + console.Reconfirmed; landed.Header.Get("Location") != want {
		t.Fatalf("got %q, want the same page %q", landed.Header.Get("Location"), want)
	}
	fresh := s.sessionOf(landed)
	if got, body := s.press(fresh, pausePath, `{}`, nil); got != http.StatusOK {
		t.Errorf("after a fresh sign-in got %d %s, want 200", got, body)
	}
}

func TestAC16EachOperatorActionIsAudited(t *testing.T) {
	s := operatorSite(t, markedPeople)
	session := s.signedInAt(time.Now())
	for _, step := range []struct {
		path string
		want int
	}{{pausePath, http.StatusOK}, {pausePath, http.StatusConflict}, {"/api/controls/unpause", http.StatusOK}} {
		if got, body := s.press(session, step.path, `{"reason":"a deploy"}`, nil); got != step.want {
			t.Fatalf("%s: got %d %s, want %d", step.path, got, body, step.want)
		}
	}
	expectAudited(t, s)
}

// expectAudited fails unless the record holds pause applied once, the refused second press and unpause, each by Sara.
func expectAudited(t *testing.T, s *consoleSite) {
	t.Helper()
	records, err := s.store.ControlRecords(10)
	if err != nil || len(records) != 3 {
		t.Fatalf("got %+v %v, want three records", records, err)
	}
	applied := 0
	for _, record := range records {
		if record.Who != sarasOperator {
			t.Errorf("got a record by %q, want %q", record.Who, sarasOperator)
		}
		if record.Outcome == store.ControlApplied {
			applied++
		}
	}
	if applied != 2 || records[0].Action != store.ControlUnpause || records[2].Action != store.ControlPause {
		t.Errorf("got %+v, want pause applied once, a refused second press and unpause", records)
	}
}

func (s *consoleSite) sessionOf(response *http.Response) *http.Cookie {
	s.t.Helper()
	for _, cookie := range response.Cookies() {
		if cookie.Name == console.SessionCookie && cookie.Value != "" {
			return cookie
		}
	}
	s.t.Fatal("the fresh sign-in gave no session")
	return nil
}
