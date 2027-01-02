package signin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// owner posts one owner's command to the routes as a caller with or without full access.
func (r *rig) owner(full bool, verb, body string) (int, string) {
	r.t.Helper()
	handler := r.s.Owner(func(*http.Request) (string, bool) { return "key:ops", full })
	request := httptest.NewRequestWithContext(r.t.Context(), http.MethodPost, OwnerPrefix+verb, strings.NewReader(body))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder.Code, recorder.Body.String()
}

const (
	verbWithdraw  = "withdraw"
	driveAsked    = `{"connection":"drive"}`
	calendarAsked = `{"connection":"calendar"}`
)

// ownerAnswers checks one owner's command: refused without operator, answered with it, and never with a token.
func (r *rig) ownerAnswers(verb, body, has string, secrets []string) {
	r.t.Helper()
	status, said := r.owner(false, verb, body)
	if status != http.StatusForbidden || !strings.Contains(said, OwnerRefused) {
		r.t.Fatalf("%s for a caller without operator gave %d %s", verb, status, said)
	}
	status, said = r.owner(true, verb, body)
	if status != http.StatusOK || !strings.Contains(said, has) {
		r.t.Fatalf("%s %s gave %d %s, want %s", verb, body, status, said, has)
	}
	for _, secret := range secrets {
		if secret != "" && strings.Contains(said, secret) {
			r.t.Fatalf("%s answered with a token: %s", verb, said)
		}
	}
}

func TestAC7AC50TheOwnersSignInRoutesAnswerAnOperatorAndNeverCarryAToken(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, SubjectOf(ann))
	r.signedIn(drive, "")
	secrets := append(r.s.Secrets(calendar, tenant, SubjectOf(ann)), r.s.Secrets(drive, tenant, "")...)
	asks := []struct{ verb, body, has string }{
		{linkField, `{"connection":"calendar","actor":"bob"}`, public + StartPath},
		{linkField, driveAsked, public + BackPath},
		{verbState, `{"connection":"calendar","actor":"ann"}`, `"state":"signed-in"`},
		{"states", `{}`, `"people":1`},
		{"list", calendarAsked, `{"actor":"ann","state":"signed-in"}`},
		{"counts", `{}`, `{"connection":"calendar","people":1}`},
		{verbWithdraw, `{"connection":"calendar","actor":"ann"}`, `"actor":"ann","revoke":"revoked","withdrawn":true`},
		{verbWithdraw, driveAsked, `"withdrawn":1`},
	}
	for _, ask := range asks {
		r.ownerAnswers(ask.verb, ask.body, ask.has, secrets)
	}
	if whose := r.events[len(r.events)-1]; whose.Who != "key:ops" || whose.Kind != "withdrawn" {
		t.Fatalf("a withdrawal through the routes is recorded under the caller, got %+v", whose)
	}
}

func TestAC6TheOwnersRoutesRefuseALinkOrStateForNoOneAndWhatFitsNothing(t *testing.T) {
	r := newRig(t)
	refusals := []struct {
		verb, body string
		status     int
		says       string
	}{
		{linkField, calendarAsked, http.StatusBadRequest, "this run has no person"},
		{verbState, calendarAsked, http.StatusBadRequest, "this run has no person"},
		{verbState, `{"connection":"keyed"}`, http.StatusBadRequest, "has no person sign-in"},
		{linkField, `{"connection":"keyed"}`, http.StatusBadRequest, "has no person sign-in"},
		{"keep", driveAsked, http.StatusNotFound, "is not a sign-in command"},
		{linkField, `not json`, http.StatusBadRequest, "not a connection and a person"},
	}
	for _, refusal := range refusals {
		if status, body := r.owner(true, refusal.verb, refusal.body); status != refusal.status ||
			!strings.Contains(body, refusal.says) {
			t.Errorf("%s %s gave %d %s", refusal.verb, refusal.body, status, body)
		}
	}
	r.store = uncounted{&broken{SignIns: r.store, fail: map[string]bool{"ReadSignIn": true}}}
	r.s = r.service(table())
	for _, verb := range []string{"states", "list", verbWithdraw} {
		status, _ := r.owner(true, verb, `{"connection":"calendar","actor":"ann"}`)
		if status != http.StatusInternalServerError {
			t.Errorf("%s on a store that fails gave %d, want 500", verb, status)
		}
	}
}

// uncounted is a store that cannot count or list its sign-ins.
type uncounted struct {
	store.SignIns
}

func (uncounted) CountSignIns(string) ([]store.SignInCount, error) {
	return nil, errBroken
}

func (uncounted) ListSignIns(string, string, string, int) ([]store.SignIn, error) {
	return nil, errBroken
}

func TestAC64OnFakesAPersonWhoWithdrewIsNoLongerCountedAndNoNameIsGiven(t *testing.T) {
	r := fakesRig(t)
	const bea = "api-key:bea"
	fakesSignIn(t, r, calendar, sam)
	fakesSignIn(t, r, calendar, bea)
	steps := []struct{ leaves, has string }{
		{"", `{"connection":"calendar","people":2}`},
		{sam, `{"connection":"calendar","people":1}`},
		{bea, `{"connection":"calendar","people":0}`},
	}
	for _, step := range steps {
		if step.leaves != "" {
			withdraw(t, r, calendar, step.leaves)
		}
		r.ownerAnswers("counts", `{}`, step.has, []string{"sam", "bea"})
	}
}

func TestAC65ALiveSignInWhoseRenewalWasRefusedIsNotCounted(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, SubjectOf(ann))
	r.signedIn(calendar, SubjectOf(bob))
	r.o.Set(func(s *vendortest.OAuthScript) { s.RejectRefresh = true })
	r.clock.add(time.Hour)
	if _, err := r.s.Token(context.Background(), calendar, tenant, SubjectOf(ann)); !errors.As(err, new(*Refused)) {
		t.Fatalf("AC-65 the refused renewal gave %v", err)
	}
	r.ownerAnswers("counts", `{}`, `{"connection":"calendar","people":1}`, []string{ann, bob})
}
