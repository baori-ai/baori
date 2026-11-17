package console

import (
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type downNetwork struct{}

func (downNetwork) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("no route")
}

func TestAC26ASignInThatCannotMakeARandomValueOrReachTheIssuerIsRefused(t *testing.T) {
	h := newHarness(t)
	h.service.options.Random = io.LimitReader(rand.Reader, 0)
	answer := httptest.NewRecorder()
	h.service.Handler().ServeHTTP(answer, httptest.NewRequest(http.MethodGet, public+StartPath, nil))
	if answer.Code != http.StatusUnauthorized {
		t.Errorf("no random source: got %d", answer.Code)
	}
	h.service.options.Random = io.LimitReader(rand.Reader, 2*stateSize+verifierSize)
	query, cookie := h.started(t, StartPath)
	if got := h.back(query.Get("state"), cookie); got.Code != http.StatusUnauthorized || sessionOf(got) != nil {
		t.Errorf("no random session id: got %d", got.Code)
	}
	for name, change := range map[string]func(*Service){
		"network down":  func(s *Service) { s.options.Network = downNetwork{} },
		"broken target": func(s *Service) { s.options.Console.Token = "%zz" },
	} {
		h := newHarness(t)
		change(h.service)
		query, cookie := h.started(t, StartPath)
		if got := h.back(query.Get("state"), cookie); got.Code != http.StatusUnauthorized {
			t.Errorf("%s: got %d", name, got.Code)
		}
	}
}

func TestAC26ASessionAndAStartedSignInLapseAndAreDropped(t *testing.T) {
	h := newHarness(t)
	clock := now
	h.service.options.Now = func() time.Time { return clock }
	query, cookie := h.started(t, StartPath)
	session := sessionOf(h.back(query.Get("state"), cookie))
	stale, _ := h.started(t, StartPath)
	request := httptest.NewRequest(http.MethodGet, public+"/api/approvals", nil)
	if _, found := h.service.Session(request); found {
		t.Error("no cookie named a person")
	}
	request.AddCookie(session)
	clock = clock.Add(sessionFor)
	if _, found := h.service.Session(request); found {
		t.Error("a lapsed session still names its person")
	}
	h.started(t, StartPath)
	if _, kept := h.service.pending[stale.Get("state")]; kept || len(h.service.sessions) != 0 {
		t.Error("a lapsed sign-in or session was kept")
	}
}
