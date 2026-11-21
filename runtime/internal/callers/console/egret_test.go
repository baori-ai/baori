package console

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/consoletable"

	_ "modernc.org/sqlite"
)

const (
	challengeID = "0123456789abcdef0123456789abcdef0123456789abcdef"
	sara        = shopName + "#00u-sara"
)

type held struct {
	id, confirmation string
	fail             bool
}

func (h *held) Hold(_ context.Context, id, confirmation string) error {
	if h.fail {
		return errors.New("down")
	}
	h.id, h.confirmation = id, confirmation
	return nil
}

// @obligation AC-30
func TestGenericIssuerStillSignsIn(t *testing.T) {
	h := newHarness(t)
	query, cookie := h.started(t, StartPath)
	answer := h.back(query.Get("state"), cookie)
	strict(t, answer.Code, sessionOf(answer))
	request := get(public+"/api/approvals", nil)
	request.AddCookie(sessionOf(answer))
	person, found := h.service.Session(request)
	if !found || person.Name() != sara || len(person.AMR) != 1 || person.AMR[0] != "uv" {
		t.Fatalf("a generic issuer signs in as %+v %v", person, found)
	}
	if h.service.PaneOrigin() != "" || strings.HasPrefix(query.Get("nonce"), stepUpNonce) {
		t.Fatal("a plain sign-in is bound to a challenge or a pane")
	}
}

// @obligation AC-29
func TestGenericStepUpIsAFreshSignInBoundToTheChallenge(t *testing.T) {
	h := newHarness(t)
	holder := &held{}
	h.service.options.Holder = holder
	query, cookie := h.started(t, StartPath+"?challenge="+challengeID+"&return=/approvals/a1")
	if query.Get("prompt") != "login" || query.Get("max_age") != "0" || query.Get("challenge") != "" {
		t.Fatalf("a generic step-up starts with %v", query)
	}
	answer := h.back(query.Get("state"), cookie)
	if answer.Header().Get("Location") != "/approvals/a1?reconfirm=done&challenge="+challengeID {
		t.Fatalf("the step-up returned to %q", answer.Header().Get("Location"))
	}
	fresh := FreshConfirmations{Service: h.service}
	want := stepup.Expected{Challenge: challengeID, Now: now}
	signed, err := fresh.VerifyConfirmation(context.Background(), holder.confirmation, want)
	if err != nil || signed.Person != sara || !signed.AuthTime.Equal(now) {
		t.Fatalf("the held sign-in confirms %+v, %v", signed, err)
	}
	refusesForgedConfirmations(t, fresh, holder.confirmation, want)
	h.service.options.Holder = &held{fail: true}
	query, cookie = h.started(t, StartPath+"?challenge="+challengeID+"&return=/approvals/a1")
	if got := h.back(query.Get("state"), cookie).Header().Get("Location"); !strings.Contains(got, NotReconfirmed) {
		t.Fatalf("a step-up that could not be held returned to %q", got)
	}
}

func refusesForgedConfirmations(t *testing.T, fresh FreshConfirmations, good string, want stepup.Expected) {
	t.Helper()
	for name, confirmation := range map[string]string{
		"no token":        "nonce-only",
		"other challenge": strings.Replace(good, challengeID, strings.Repeat("f", 48), 1),
		"bad token":       strings.SplitN(good, " ", 2)[0] + " not.a.token",
	} {
		if _, err := fresh.VerifyConfirmation(context.Background(), confirmation, want); err == nil {
			t.Fatalf("%s confirmed the challenge", name)
		}
	}
}

type egretStub struct {
	person callers.Person
	err    error
}

func (e egretStub) Exchange(context.Context, string, store.ConsolePending) (callers.Person, error) {
	return e.person, e.err
}

// keptSignIn says a session still names the Egret person with when and how they signed in.
func keptSignIn(person callers.Person) bool {
	return person.Issuer == "egret" && person.AuthTime.Equal(now.Add(-1e9)) && len(person.AMR) == 1 &&
		person.AMR[0] == "webauthn"
}

func runTable(t *testing.T, path string) *consoletable.Table {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	for _, statement := range consoletable.Steps("INTEGER") {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	return consoletable.New(consoletable.Dialect{DB: db, Q: func(q string) string { return q }})
}

// @obligation AC-41
func TestEgretSessionSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.db")
	h := newHarness(t)
	h.service.options.Sessions = runTable(t, path)
	h.service.options.Console.PaneOrigin = "https://app.egret.example"
	h.service.options.Exchanger = egretStub{person: callers.Person{
		Kind: callers.KindUser, Issuer: "egret", Subject: "user-sara", AuthTime: now.Add(-1e9),
		AMR: []string{"webauthn"},
	}}
	query, cookie := h.started(t, StartPath)
	answer := h.back(query.Get("state"), cookie)
	session := sessionOf(answer)
	if session == nil || !session.Partitioned || session.SameSite != http.SameSiteNoneMode {
		t.Fatalf("the Egret session cookie is %+v", session)
	}
	restarted := New(h.service.options)
	restarted.options.Sessions = runTable(t, path)
	request := get(public+"/console/pane", nil)
	request.AddCookie(session)
	person, found := restarted.Session(request)
	if !found || !keptSignIn(person) {
		t.Fatalf("after a restart the session reads %+v %v", person, found)
	}
	h.service.options.Exchanger = egretStub{err: errors.New("refused")}
	query, cookie = h.started(t, StartPath)
	if code := h.back(query.Get("state"), cookie).Code; code != http.StatusUnauthorized {
		t.Fatalf("a refused Egret exchange answered %d", code)
	}
	if _, bound := ChallengeOf("stepup." + challengeID + ".n"); !bound {
		t.Fatal("a step-up nonce names no challenge")
	}
}

// @obligation AC-40
func TestSignInAuditRecordsNameWhoAndWhenWithoutSecrets(t *testing.T) {
	h := newHarness(t)
	query, cookie := h.started(t, StartPath)
	answer := h.back(query.Get("state"), cookie)
	h.back("replayed-state", cookie)
	written := fmt.Sprintf("%+v", h.events)
	for _, value := range []string{query.Get("state"), query.Get("nonce"), code, secret, sessionOf(answer).Value} {
		if strings.Contains(written, value) {
			t.Fatalf("an audit record holds a secret value: %s", written)
		}
	}
	finished := slices.ContainsFunc(h.events, func(e Event) bool {
		return e.Kind == "signed-in" && e.Who == sara && e.Issuer == shopName && e.At.Equal(now)
	})
	refusedState := slices.ContainsFunc(h.events, func(e Event) bool { return e.Reason == "state" })
	if !finished || !refusedState {
		t.Fatalf("want a signed-in record naming who and when, and a refused record, got %+v", h.events)
	}
}
