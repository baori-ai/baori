package server_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	loopHost  = "127.0.0.1:4317"
	loopPeer  = "127.0.0.1:5000"
	jsonType  = "application/json"
	evilHost  = "evil.example:4317"
	evilPage  = "https://evil.example"
	crossSite = "cross-site"
)

// refusedRequest is a way a request may look wrong.
type refusedRequest struct {
	name  string
	shape func(*http.Request)
	want  int
}

func withType(contentType string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Content-Type", contentType) }
}

func refusedRequests() []refusedRequest {
	return []refusedRequest{
		{"text/plain", withType("text/plain"), http.StatusUnsupportedMediaType},
		{"no content type", withType(""), http.StatusUnsupportedMediaType},
		{"a type that cannot be read", withType(";;"), http.StatusUnsupportedMediaType},
		{"cross-site fetch", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", crossSite) }, http.StatusForbidden},
		{"another origin", func(r *http.Request) { r.Header.Set("Origin", evilPage) }, http.StatusForbidden},
		{"a host that is not loopback", func(r *http.Request) { r.Host = evilHost }, http.StatusForbidden},
	}
}

func post(ctx context.Context, t *testing.T, s *site, path string, shape func(*http.Request)) int {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url+path, strings.NewReader(`{"name":"x"}`))
	req.Header.Set("Authorization", devBearer)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", jsonType)
	shape(req)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer closeBody(resp)
	return resp.StatusCode
}

// @obligation AC-27
func TestAPostThatLooksWrongIsRefusedEverywhereAndChangesNothing(t *testing.T) {
	ctx := context.Background()
	for _, tc := range refusedRequests() {
		for _, path := range []string{runsPath, approvePath + "%s", "/api/parked/any", eventPath, "/api/reload"} {
			t.Run(tc.name+" on "+path, func(t *testing.T) {
				s := newSite(t)
				runID := s.startRefund()
				s.engine.Wait()
				id := s.pendingID()
				got := post(ctx, t, s, strings.ReplaceAll(path, "%s", id), tc.shape)
				expect(t, "status", got, tc.want)
				runs, _ := s.store.Runs("")
				expect(t, "runs", len(runs), 1)
				expect(t, "the approval is unanswered", s.pendingID(), id)
				expect(t, "run status", s.status(runID), store.RunWaiting)
			})
		}
	}
}

func TestARefusalAnswersASentenceInJSON(t *testing.T) {
	for _, tc := range refusedRequests() {
		t.Run(tc.name, func(t *testing.T) {
			s := newSite(t)
			r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, eventPath, http.NoBody)
			r.Header.Set("Authorization", devBearer)
			r.Host = loopHost
			r.Header.Set("Content-Type", jsonType)
			tc.shape(r)
			w := httptest.NewRecorder()
			s.server.Handler().ServeHTTP(w, r)
			expect(t, "status", w.Code, tc.want)
			expect(t, "has a sentence", field(t, w.Body.String(), "error") != "", true)
		})
	}
}

func TestReadingFromAHostThatIsNotLoopbackIsRefused(t *testing.T) {
	s := newSite(t)
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/agents", http.NoBody)
	r.Header.Set("Authorization", devBearer)
	r.Host = evilHost
	w := httptest.NewRecorder()
	s.server.Handler().ServeHTTP(w, r)
	expect(t, "status", w.Code, http.StatusForbidden)
}

func TestWhatARealClientSendsStillPasses(t *testing.T) {
	cases := []struct {
		name  string
		shape func(*http.Request)
	}{
		{"json", func(*http.Request) {}},
		{"json with a charset", withType(jsonType + "; charset=utf-8")},
		{"same origin", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-origin") }},
		{"localhost", func(r *http.Request) { r.Host = "localhost:4317" }},
		{"ipv6 loopback", func(r *http.Request) { r.Host = "[::1]:4317" }},
		{"loopback with no port", func(r *http.Request) { r.Host = "127.0.0.1" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expect(t, "status", post(context.Background(), t, newSite(t), eventPath, tc.shape), http.StatusOK)
		})
	}
}

func TestAllowRemoteLetsAnyHostInButKeepsTheOtherChecks(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	memoryStore := memory.New()
	e := engine.New(engine.Options{Store: memoryStore, Worker: workertest.New(), Hub: events.NewHub(), Logger: logger})
	defer e.Close()
	api := server.New(server.Options{
		Engine: e, Store: memoryStore, Hub: events.NewHub(), Logger: logger, AllowRemote: true,
		Plans: server.NewPlans(fstest.MapFS{}, noCheck),
	}).Handler()
	request := func() *http.Request {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/reload", http.NoBody)
		r.Header.Set("Authorization", devBearer)
		r.Host = evilHost
		r.RemoteAddr = loopPeer
		return r
	}
	allowed := request()
	allowed.Header.Set("Content-Type", jsonType)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, allowed)
	expect(t, "status with json", w.Code, http.StatusOK)
	w = httptest.NewRecorder()
	api.ServeHTTP(w, request())
	expect(t, "status without", w.Code, http.StatusUnsupportedMediaType)
}

// @obligation AC-1002
func TestAC1002AFormPostIsLetPastTheJSONCheckOnlyOnOneWebhookPath(t *testing.T) {
	s := newSite(t)
	for path, want := range map[string]int{
		"/webhooks/nobody":         http.StatusNotFound,
		"/webhooks/nobody/answers": http.StatusNotFound,
		"/webhooks/nobody/other":   http.StatusUnsupportedMediaType,
		"/webhooks/":               http.StatusUnsupportedMediaType,
		runsPath:                   http.StatusUnsupportedMediaType,
		reloadPath:                 http.StatusUnsupportedMediaType,
	} {
		got := post(context.Background(), t, s, path, withType(formType))
		expect(t, "a form POST to "+path, got, want)
	}
	for _, refused := range refusedRequests() {
		if refused.want != http.StatusForbidden {
			continue
		}
		form := func(r *http.Request) {
			r.Header.Set("Content-Type", formType)
			refused.shape(r)
		}
		expect(t, refused.name+" with a form to a webhook", post(context.Background(), t, s, "/webhooks/nobody", form),
			http.StatusForbidden)
	}
}
