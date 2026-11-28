package rest_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

const (
	retryAfterKey = "Retry-After"
	provider      = "Azure"
	entityTag     = `"v2"`
	fakeToken     = "fake-token-value"
	bodySecret    = "fake-body-marker"
	sentSecret    = "fake-request-marker"
)

type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	slept  []time.Duration
	refuse bool
}

func newClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.refuse {
		return context.Canceled
	}
	c.now = c.now.Add(d)
	c.slept = append(c.slept, d)
	return nil
}

func (c *fakeClock) waits() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.slept...)
}

type answer struct {
	status int
	body   string
	header map[string]string
}

type seen struct {
	method string
	path   string
	header http.Header
	body   string
}

type recorder struct {
	mu   sync.Mutex
	got  []seen
	next []answer
}

func (r *recorder) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	r.mu.Lock()
	r.got = append(r.got, seen{
		method: req.Method, path: req.URL.RequestURI(), header: req.Header.Clone(), body: string(body),
	})
	one := r.next[0]
	if len(r.next) > 1 {
		r.next = r.next[1:]
	}
	r.mu.Unlock()
	for name, value := range one.header {
		w.Header().Set(name, value)
	}
	w.WriteHeader(one.status)
	_, _ = io.WriteString(w, one.body)
}

func (r *recorder) calls() []seen {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]seen(nil), r.got...)
}

func serve(t *testing.T, answers ...answer) (*rest.Client, *recorder, *fakeClock) {
	t.Helper()
	rec := &recorder{next: answers}
	server := httptest.NewServer(rec)
	t.Cleanup(server.Close)
	clock := newClock()
	client := &rest.Client{
		Provider: provider, Base: server.URL, EndpointKey: "BAORI_DRIVERS_AZURE_ENDPOINT", Clock: clock,
		Retry: rest.Retry{Jitter: func(capped time.Duration) time.Duration { return capped }},
	}
	return client, rec, clock
}

func get(path string) rest.Request {
	return rest.Request{Method: http.MethodGet, Path: path}
}

// @obligation AC-2
func TestAC2OnlyA429OrA5xxAnswerIsRetried(t *testing.T) {
	cases := []struct {
		name   string
		status int
		calls  int
	}{
		{"too many requests", 429, 5},
		{"server error", 500, 5},
		{"unavailable", 503, 5},
		{"bad request", 400, 1},
		{"forbidden", 403, 1},
		{"not found", 404, 1},
		{"conflict", 409, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, rec, _ := serve(t, answer{status: tc.status})
			if _, err := client.Do(context.Background(), get("/x")); !rest.IsStatus(err, tc.status) {
				t.Fatalf("got %v, want a refusal with %d", err, tc.status)
			}
			if got := len(rec.calls()); got != tc.calls {
				t.Fatalf("sent %d times, want %d", got, tc.calls)
			}
		})
	}
}

// @obligation AC-2
func TestAC2ARetryWaitsTheRetryAfterTheProviderGave(t *testing.T) {
	later := time.Date(2026, 11, 28, 12, 0, 7, 0, time.UTC).Format(http.TimeFormat)
	cases := []struct {
		name  string
		after string
		want  time.Duration
	}{
		{"in seconds", "3", 3 * time.Second},
		{"as a date", later, 7 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, rec, clock := serve(t, answer{status: 429, header: map[string]string{retryAfterKey: tc.after}},
				answer{status: 200, body: `{}`})
			if _, err := client.Do(context.Background(), get("/x")); err != nil || len(rec.calls()) != 2 {
				t.Fatalf("got %v after %d calls", err, len(rec.calls()))
			}
			if got := clock.waits(); len(got) != 1 || got[0] != tc.want {
				t.Fatalf("waited %v, want %v", got, tc.want)
			}
		})
	}
}

// @obligation AC-2
func TestAC2TheJitteredWaitIsCappedExponential(t *testing.T) {
	client, _, clock := serve(t, answer{status: 503})
	client.Retry = rest.Retry{
		Attempts: 6, Base: time.Second, Ceiling: 4 * time.Second,
		Jitter: func(time.Duration) time.Duration { return time.Hour },
	}
	_, _ = client.Do(context.Background(), get("/x"))
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 4 * time.Second, 4 * time.Second}
	got := clock.waits()
	if len(got) != len(want) {
		t.Fatalf("waited %v, want %v", got, want)
	}
	for at := range want {
		if got[at] != want[at] {
			t.Fatalf("waited %v, want %v", got, want)
		}
	}
}

// @obligation AC-2
func TestAC2RetriesStopAtTheOverallDeadline(t *testing.T) {
	client, rec, clock := serve(t, answer{status: 429, header: map[string]string{retryAfterKey: "600"}})
	client.Deadline = 2 * time.Minute
	if _, err := client.Do(context.Background(), get("/x")); !rest.IsStatus(err, 429) {
		t.Fatalf("got %v, want the 429", err)
	}
	if len(rec.calls()) != 1 || len(clock.waits()) != 0 {
		t.Fatalf("sent %d and waited %v, want one call and no wait past the deadline", len(rec.calls()), clock.waits())
	}
}

// @obligation AC-2
func TestAC2AnAnswerOverTheCapIsRefusedAndNotRetried(t *testing.T) {
	client, rec, _ := serve(t, answer{status: 200, body: strings.Repeat(bodySecret, 10)})
	client.AnswerLimit = 32
	_, err := client.Do(context.Background(), get("/x"))
	var refused *rest.Error
	if !errors.As(err, &refused) || refused.TooLarge != 32 || rest.Retried(err) || len(rec.calls()) != 1 {
		t.Fatalf("got %v after %d calls, want one refusal over the 32 byte cap", err, len(rec.calls()))
	}
	if strings.Contains(err.Error(), bodySecret) {
		t.Fatalf("the error %q holds the answer", err)
	}
}

// @obligation AC-2
func TestAC2ATestRunRefusesAHostThatIsNotLocal(t *testing.T) {
	client := &rest.Client{Provider: provider, Base: "https://management.azure.com", EndpointKey: "BAORI_X_ENDPOINT"}
	_, err := client.Do(context.Background(), get("/subscriptions"))
	if !errors.Is(err, rest.ErrNotLocal) || !strings.Contains(err.Error(), "BAORI_X_ENDPOINT") {
		t.Fatalf("got %v, want ErrNotLocal naming the endpoint key", err)
	}
}

// @obligation AC-2
func TestAC2AnAbsoluteAddressOnAnotherHostIsRefusedBeforeItIsSent(t *testing.T) {
	client, rec, _ := serve(t, answer{status: 200})
	cases := []string{"http://localhost:1/steal", "https://" + strings.TrimPrefix(client.Base, "http://") + "/x"}
	for _, address := range cases {
		if _, err := client.Do(context.Background(), get(address)); !errors.Is(err, rest.ErrForeignHost) {
			t.Fatalf("%s gave %v, want ErrForeignHost", address, err)
		}
	}
	if len(rec.calls()) != 0 {
		t.Fatalf("sent %d calls, want none", len(rec.calls()))
	}
}

// @obligation AC-2
func TestAC2NoTokenOrBodyReachesAnErrorOrALogLine(t *testing.T) {
	client, rec, _ := serve(t, answer{status: 500, body: `{"error":{"code":"Internal","message":"` + bodySecret + `"}}`})
	var logged bytes.Buffer
	client.Logger = slog.New(slog.NewJSONHandler(&logged, nil))
	client.Tokens = rest.Static(fakeToken)
	request := rest.Request{Method: http.MethodPut, Path: "/apps/a", JSON: map[string]string{"secret": sentSecret}}
	_, err := client.Do(context.Background(), request)
	if err == nil || !rest.IsCode(err, "Internal") {
		t.Fatalf("got %v, want the 500 Internal refusal", err)
	}
	if rec.calls()[0].header.Get("Authorization") != "Bearer "+fakeToken {
		t.Fatalf("the token was not sent as a bearer")
	}
	for _, text := range []string{err.Error(), logged.String()} {
		for _, secret := range []string{fakeToken, bodySecret, sentSecret} {
			if strings.Contains(text, secret) {
				t.Fatalf("%q holds %q", text, secret)
			}
		}
	}
	if strings.Count(logged.String(), "provider call retried") != 4 {
		t.Fatalf("logged %s, want four retry lines", logged.String())
	}
}

func TestIfMatchIsSentAndTheEntityTagIsRead(t *testing.T) {
	client, rec, _ := serve(t, answer{status: 200, header: map[string]string{"ETag": entityTag}}, answer{status: 412})
	first, err := client.Do(context.Background(), get("/apps/a"))
	if err != nil || first.ETag() != entityTag {
		t.Fatalf("got %q, %v, want the entity tag", first.ETag(), err)
	}
	_, err = client.Do(context.Background(), rest.Request{Method: http.MethodPut, Path: "/apps/a", IfMatch: first.ETag()})
	if !rest.IsStatus(err, http.StatusConflict, http.StatusPreconditionFailed) {
		t.Fatalf("got %v, want 412", err)
	}
	if got := rec.calls()[1].header.Get("If-Match"); got != entityTag {
		t.Fatalf("If-Match was %q", got)
	}
}

func TestAJSONRequestIsWrittenAndItsAnswerRead(t *testing.T) {
	client, rec, _ := serve(t, answer{status: 200, body: `{"name":"a"}`})
	var out struct {
		Name string `json:"name"`
	}
	query := map[string][]string{"api-version": {"2026-07-01"}}
	request := rest.Request{Method: http.MethodPost, Path: "/apps", Query: query, JSON: map[string]int{"n": 1}}
	if _, err := client.Call(context.Background(), request, &out); err != nil || out.Name != "a" {
		t.Fatalf("got %+v, %v", out, err)
	}
	call := rec.calls()[0]
	if call.body != `{"n":1}` || call.header.Get("Content-Type") != "application/json" ||
		call.path != "/apps?api-version=2026-07-01" {
		t.Fatalf("sent %+v", call)
	}
}

func TestAnAnswerThatIsNotJSONIsRefusedWhenRead(t *testing.T) {
	client, _, _ := serve(t, answer{status: 200, body: `not json`})
	var out map[string]any
	if _, err := client.Call(context.Background(), get("/x"), &out); err == nil {
		t.Fatal("a body that is not JSON was read")
	}
	if answer, err := client.Call(context.Background(), get("/x"), nil); err != nil || answer.Status != 200 {
		t.Fatalf("got %+v, %v, want the answer unread", answer, err)
	}
}
