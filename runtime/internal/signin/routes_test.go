package signin

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/proxied"
)

func (r *rig) serve(method, target string, form url.Values) (served, string) {
	r.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	request := httptest.NewRequestWithContext(context.Background(), method, target, body)
	if form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	request.Host = "evil.example"
	request.Header.Set("X-Forwarded-Host", "evil.example")
	recorder := httptest.NewRecorder()
	r.s.Handler().ServeHTTP(recorder, request)
	response := recorder.Result()
	defer func() { _ = response.Body.Close() }()
	text, _ := io.ReadAll(response.Body)
	return served{StatusCode: response.StatusCode, Header: response.Header}, string(text)
}

type served struct {
	StatusCode int
	Header     http.Header
}

func pageHeaders(t *testing.T, response served) {
	t.Helper()
	csp := response.Header.Get("Content-Security-Policy")
	if response.Header.Get("Cache-Control") != "no-store" || response.Header.Get("X-Frame-Options") != "DENY" ||
		!strings.Contains(csp, "frame-ancestors 'none'") || !strings.Contains(csp, "default-src 'none'") {
		t.Fatalf("AC-46 the page must be no-store and refuse framing, got %v", response.Header)
	}
}

// The page is read with each run of white space as one space, as HTML reads it, since Prettier may break a tag over
// lines.
func TestAC36TheStartPageNamesTheConnectionTheToolAndWhatBaoriMayReadBeforeTheVendor(t *testing.T) {
	r := newRig(t)
	link := r.link(calendar, ann)
	response, text := r.serve(http.MethodGet, StartPath+"?link="+link, nil)
	pageHeaders(t, response)
	text = strings.Join(strings.Fields(text), " ")
	for _, want := range []string{
		"Sign in to calendar", "Baori will be able to", "<li>read</li>", "<li>write</li>",
		`<button class="main" type="submit"`, "Withdraw my sign-in", "focus-visible", "max-width: 30rem",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("AC-47 the start page lacks %q:\n%s", want, text)
		}
	}
	response, _ = r.serve(http.MethodPost, StartPath+"?return_to=https://evil.example", url.Values{linkField: {link}})
	location := response.Header.Get("Location")
	if response.StatusCode != http.StatusSeeOther || !strings.HasPrefix(location, "https://"+vendorHost+"/authorize?") ||
		!strings.Contains(location, url.QueryEscape(public+BackPath)) || strings.Contains(location, "evil") {
		t.Fatalf("AC-20 the start must send the person to the vendor with the public redirect only, got %q", location)
	}
	if response, _ := r.serve(http.MethodPost, StartPath, url.Values{linkField: {link}}); response.StatusCode != 410 {
		t.Fatalf("AC-33 a used link must be refused, got %d", response.StatusCode)
	}
	if response, _ := r.serve(http.MethodGet, StartPath+"?link=nope", nil); response.StatusCode != 410 {
		t.Fatalf("an unknown link must be refused, got %d", response.StatusCode)
	}
}

func TestAC23TheRedirectPageNamesEachOutcomeAndNeverEchoesAVendorValue(t *testing.T) {
	r := newRig(t)
	address, _ := r.s.Start(r.link(calendar, ann))
	back := r.approve(address, ann, "")
	response, text := r.serve(http.MethodGet, BackPath+"?"+back.Encode()+"&error_description=%3Cscript%3E", nil)
	pageHeaders(t, response)
	if response.StatusCode != http.StatusOK || !strings.Contains(text, "You are signed in to calendar") ||
		strings.Contains(text, back.Get("code")) || strings.Contains(text, back.Get("state")) ||
		strings.Contains(text, "<script>") {
		t.Fatalf("the redirect page gave %d:\n%s", response.StatusCode, text)
	}
	if response, _ := r.serve(http.MethodGet, BackPath+"?state=x", nil); response.StatusCode != 400 {
		t.Fatalf("AC-21 a reused state must say sign-in did not complete, got %d", response.StatusCode)
	}
}

func TestAC23EveryOutcomeHasPlainWords(t *testing.T) {
	for _, outcome := range []Outcome{
		{Kind: outcomeCancelled},
		{Kind: outcomeMissing, Missing: []string{writeScope}},
		{Kind: outcomeUnreachable},
		{Kind: outcomeExpired},
		{Kind: outcomeRefused},
		{Kind: outcomeAlready},
	} {
		shown := outcomePage(outcome)
		if len(shown.Lines) == 0 || (outcome.Kind != outcomeAlready && shown.Title != "Sign-in did not complete") {
			t.Fatalf("the outcome %s has no plain words: %+v", outcome.Kind, shown)
		}
	}
}

func TestAC46ThePagesAreRateLimitedPerTenantAndSource(t *testing.T) {
	r := newRig(t)
	var last int
	for range pageLimit + 1 {
		response, _ := r.serve(http.MethodGet, StartPath+"?link=x", nil)
		last = response.StatusCode
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("the page past the limit gave %d", last)
	}
	r.clock.add(time.Minute)
	if response, _ := r.serve(http.MethodGet, StartPath+"?link=x", nil); response.StatusCode == 429 {
		t.Fatal("the limit must open again after a minute")
	}
	if source(&http.Request{RemoteAddr: "no-port"}) != "no-port" || origin("%zz") != "" {
		t.Fatal("an odd source or address must still be read")
	}
}

func TestEachCallerAProxyNamesIsCountedUnderItsOwnAddress(t *testing.T) {
	proxiedFrom := func(caller string) *http.Request {
		r := &http.Request{RemoteAddr: "127.0.0.1:50000", Header: http.Header{}}
		r.Header.Set(proxied.Header, caller)
		return r
	}
	if source(proxiedFrom("203.0.113.7")) != "203.0.113.7" || source(proxiedFrom("198.51.100.9")) != "198.51.100.9" {
		t.Fatal("two callers a proxy named shared one bucket")
	}
	remote := &http.Request{RemoteAddr: "192.0.2.10:40000", Header: http.Header{proxied.Header: {"198.51.100.9"}}}
	if source(remote) != "192.0.2.10" {
		t.Fatal("a remote connection chose its own bucket by naming a caller")
	}
}

func TestAC46TheLimiterForgetsSpentWindowsAndKeysByTheGuardsTenant(t *testing.T) {
	r := newRig(t)
	r.s.cfg.Tenant = "tenant-2"
	for i := range 50 {
		r.s.limits.allow(strconv.Itoa(i), r.clock.Now())
	}
	r.clock.add(time.Minute)
	r.serve(http.MethodGet, StartPath+"?link=x", nil)
	r.s.limits.mu.Lock()
	defer r.s.limits.mu.Unlock()
	if len(r.s.limits.windows) != 1 || r.s.limits.windows["tenant-2\x00192.0.2.1"].count != 1 {
		t.Fatalf("want only the live window of the guard's tenant, got %v", r.s.limits.windows)
	}
}

func TestAC24AC70ASlowCodeExchangeFailsOnceWithNoRetryAndNothingStored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		address, _ := r.s.Start(r.link(calendar, ann))
		back := r.approve(address, ann, "")
		r.o.Set(func(s *vendortest.OAuthScript) { s.Delay = defaultTimeout + time.Second })
		if got := r.s.Back(context.Background(), back); got.Kind != outcomeUnreachable {
			t.Fatalf("a slow token answer gave %+v", got)
		}
		if exchanges, _ := r.o.Counts(); exchanges != 1 {
			t.Fatalf("the code exchange was tried %d times", exchanges)
		}
		if _, err := r.row(calendar, ann); err == nil {
			t.Fatal("a slow exchange stored a sign-in")
		}
		r.o.Close()
		synctest.Wait()
	})
}
