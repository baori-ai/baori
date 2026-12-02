package chain

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// codeKeyRemoved is the chain code the refusal tests answer.
const codeKeyRemoved = "policy-key-removed"

// callerA is the caller whose burst the limiter tests spend.
const callerA = "192.0.2.1"

type clock struct{ now time.Time }

func (c *clock) Now() time.Time                           { return c.now }
func (*clock) Sleep(context.Context, time.Duration) error { return nil }

func decodeRefusal(t *testing.T, answer *httptest.ResponseRecorder) refusalBody {
	t.Helper()
	var body refusalBody
	if err := json.Unmarshal(answer.Body.Bytes(), &body); err != nil {
		t.Fatalf("got a refusal body that does not read: %v", err)
	}
	return body
}

// @obligation AC-36
// TestLimiterRefusesABurst proves one caller gets 6 uploads a minute and the seventh is refused, an upload started 59
// seconds ago still counts while one started exactly a minute or 61 seconds ago does not, and another caller is not
// held back by the first.
func TestLimiterRefusesABurst(t *testing.T) {
	start := time.Unix(1_000_000, 0)
	at := &clock{now: start}
	limiter := NewLimiter(at)
	for i := range UploadsPerMinute {
		done, ok := limiter.Take(callerA)
		if !ok {
			t.Fatalf("got upload %d refused, want it taken", i+1)
		}
		done()
		done()
	}
	cases := []struct {
		name   string
		after  time.Duration
		caller string
		want   bool
	}{
		{"the seventh at once", 0, callerA, false},
		{"another caller", 0, "192.0.2.2", true},
		{"one second before the minute", 59 * time.Second, callerA, false},
		{"exactly at the minute", 60 * time.Second, callerA, true},
		{"one second after the minute", 61 * time.Second, callerA, true},
	}
	for _, c := range cases {
		at.now = start.Add(c.after)
		done, ok := limiter.Take(c.caller)
		if ok != c.want {
			t.Fatalf("%s: got taken %v, want %v", c.name, ok, c.want)
		}
		if ok {
			done()
		}
	}
}

// @obligation AC-36
// TestLimiterHoldsTwoInFlight proves a third upload while two run is refused, and taken once one ends.
func TestLimiterHoldsTwoInFlight(t *testing.T) {
	limiter := NewLimiter(&clock{now: time.Unix(1, 0)})
	first, _ := limiter.Take("a")
	if _, ok := limiter.Take("b"); !ok {
		t.Fatalf("got the second upload refused, want it taken")
	}
	if _, ok := limiter.Take("c"); ok {
		t.Fatalf("got a third upload in flight taken, want it refused")
	}
	first()
	if _, ok := limiter.Take("c"); !ok {
		t.Fatalf("got the upload refused after one ended, want it taken")
	}
}

// TestLimiterForgetsCallersOutsideTheWindow proves the limiter drops callers with no upload in the window once it
// remembers its bound.
func TestLimiterForgetsCallersOutsideTheWindow(t *testing.T) {
	at := &clock{now: time.Unix(1, 0)}
	limiter := &Limiter{PerMinute: 1, InFlight: maxCallers + 1, Clock: at}
	for i := range maxCallers {
		limiter.Take("caller-" + strconv.Itoa(i))
	}
	at.now = at.now.Add(time.Minute)
	limiter.Take("one-more")
	if len(limiter.starts) != 1 {
		t.Fatalf("got %d callers remembered, want 1", len(limiter.starts))
	}
}

// @obligation AC-36
// TestLimitAnswersTooManyUploads proves the route middleware answers 429 too-many-uploads with its sentence once the
// caller's burst is spent, without running the handler.
func TestLimitAnswersTooManyUploads(t *testing.T) {
	runs := 0
	handler := Limit(SourceRoute(), NewLimiter(&clock{now: time.Unix(1, 0)}), http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			runs++
			w.WriteHeader(http.StatusCreated)
		}))
	var answer *httptest.ResponseRecorder
	for range UploadsPerMinute + 1 {
		answer = httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/_baori/v1/sources/x", http.NoBody)
		request.RemoteAddr = "192.0.2.1:4000"
		handler.ServeHTTP(answer, request)
	}
	body := decodeRefusal(t, answer)
	if answer.Code != http.StatusTooManyRequests || body.Code != CodeTooManyUploads || runs != UploadsPerMinute {
		t.Fatalf("got %d %+v after %d runs, want 429 too-many-uploads after %d", answer.Code, body, runs,
			UploadsPerMinute)
	}
	if got := CallerOf(&http.Request{RemoteAddr: "no-port"}); got != "no-port" {
		t.Fatalf("got caller %q, want the address as it came", got)
	}
}

// @obligation AC-48
// TestIPv6CallersCountByTheirBlock proves the upload limiter counts an IPv6 caller by its /64, so moving to another
// address of the same block does not start a new count, while IPv4 callers and other blocks count apart.
func TestIPv6CallersCountByTheirBlock(t *testing.T) {
	same := CallerOf(&http.Request{RemoteAddr: "[2001:db8:1:2::1]:4000"})
	if other := CallerOf(&http.Request{RemoteAddr: "[2001:db8:1:2:ffff::9%eth0]:4001"}); other != same {
		t.Fatalf("got %q and %q for one /64, want one caller", same, other)
	}
	if next := CallerOf(&http.Request{RemoteAddr: "[2001:db8:1:3::1]:4000"}); next == same {
		t.Fatalf("got one caller %q for two /64 blocks", next)
	}
	if got := CallerOf(&http.Request{RemoteAddr: "[::ffff:192.0.2.1]:4000"}); got != "::ffff:192.0.2.1" {
		t.Fatalf("got caller %q for a mapped IPv4 address, want the address", got)
	}
}

// @obligation AC-36
// TestBodyLimitRefusesOverTheRouteLimit proves a body declared over the limit is refused with 413 body-too-large
// before the handler runs, and a body with no length stops at the limit where the handler tells it by IsTooLarge.
func TestBodyLimitRefusesOverTheRouteLimit(t *testing.T) {
	route := Route{MaxBody: 8, Codes: map[int][]string{http.StatusRequestEntityTooLarge: {CodeBodyTooLarge}}}
	var readErr error
	handler := BodyLimit(route, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, readErr = io.ReadAll(r.Body)
	}))
	declared := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/", strings.NewReader("0123456789"))
	answer := httptest.NewRecorder()
	handler.ServeHTTP(answer, declared)
	if body := decodeRefusal(t, answer); answer.Code != http.StatusRequestEntityTooLarge ||
		body.Code != CodeBodyTooLarge || readErr != nil {
		t.Fatalf("got %d %+v, want 413 body-too-large before any read", answer.Code, body)
	}
	body := io.MultiReader(strings.NewReader("0123456789"))
	streamed := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/", body)
	streamed.ContentLength = -1
	handler.ServeHTTP(httptest.NewRecorder(), streamed)
	if !IsTooLarge(readErr) {
		t.Fatalf("got %v reading a body over the limit, want IsTooLarge", readErr)
	}
	if IsTooLarge(io.EOF) {
		t.Fatalf("got another error read as too large")
	}
}

// @obligation AC-36
// TestRouteRefusalsAnswerTheirStatusAndSentence proves a route code answers its schema status, a C10 code answers
// 409 chain-refused with the chain code and its sentence, another server code answers 500, and the path digest is
// checked before any lookup.
func TestRouteRefusalsAnswerTheirStatusAndSentence(t *testing.T) {
	cases := []struct {
		route Route
		code  string
		want  Refused
	}{
		{PolicyRoute(), "signer-not-trusted", Refused{Status: http.StatusForbidden, Code: "signer-not-trusted"}},
		{
			PolicyRoute(), codeKeyRemoved,
			Refused{Status: http.StatusConflict, Code: CodeChainRefused, ChainCode: codeKeyRemoved},
		},
		{SourceRoute(), codeKeyRemoved, Refused{Status: http.StatusInternalServerError, Code: codeKeyRemoved}},
		{PolicyRoute(), CodeStateNotWritable, Refused{Status: http.StatusInternalServerError, Code: CodeStateNotWritable}},
	}
	for _, c := range cases {
		if got := c.route.Refuse(c.code); got != c.want {
			t.Fatalf("got %+v for %s, want %+v", got, c.code, c.want)
		}
	}
	answer := httptest.NewRecorder()
	WriteRefusal(answer, PolicyRoute().Refuse(codeKeyRemoved))
	body := decodeRefusal(t, answer)
	if answer.Code != http.StatusConflict || body.ChainCode != codeKeyRemoved ||
		body.Sentence != Sentence(codeKeyRemoved) || answer.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %+v, want 409 with the chain code and its sentence", answer.Code, body)
	}
	digests := map[string]bool{"sha256:" + strings.Repeat("0a", 32): true, "sha256:ABC": false, "md5:00": false}
	for digest, want := range digests {
		mux := http.NewServeMux()
		var ok bool
		mux.HandleFunc(PolicyPattern, func(_ http.ResponseWriter, r *http.Request) { _, ok = PolicyRoute().Digest(r) })
		path := "/_baori/v1/policies/" + digest
		mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodPut, path, nil))
		if ok != want {
			t.Fatalf("got %v for the path digest %s, want %v", ok, digest, want)
		}
	}
}

// TestLimiterPageCapCountsAllCallers proves a limiter with a page cap refuses once all callers together reached it, and
// counts again after the minute.
func TestLimiterPageCapCountsAllCallers(t *testing.T) {
	start := time.Unix(1_000_000, 0)
	at := &clock{now: start}
	limiter := &Limiter{PerMinute: 5, PerPage: 2, InFlight: 10, Clock: at}
	for _, caller := range []string{callerA, "192.0.2.2"} {
		if _, ok := limiter.Take(caller); !ok {
			t.Fatalf("got %s refused under the page cap", caller)
		}
	}
	if _, ok := limiter.Take("192.0.2.3"); ok {
		t.Fatal("got a third caller taken past the page cap")
	}
	at.now = start.Add(time.Minute)
	if _, ok := limiter.Take("192.0.2.3"); !ok {
		t.Fatal("got a caller refused after the minute")
	}
}
