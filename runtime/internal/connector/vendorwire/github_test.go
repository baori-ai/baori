package vendorwire_test

import (
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendorwire"
)

const (
	owner = "owner"
	repo  = "repo"
)

const limitBody = `{"message":"API rate limit exceeded for user."}`

func gitHubHeader(pairs ...string) http.Header {
	header := http.Header{}
	header.Set("X-GitHub-Request-Id", "0A1B:2C3D")
	for at := 0; at+1 < len(pairs); at += 2 {
		header.Set(pairs[at], pairs[at+1])
	}
	return header
}

func TestAC23GitHubWaitReadsRetryAfterThenTheResetThenAMinute(t *testing.T) {
	now := time.Unix(1767225600, 0)
	reset := strconv.FormatInt(now.Add(90*time.Second).Unix(), 10)
	cases := []struct {
		name   string
		status int
		header http.Header
		body   string
		wait   time.Duration
		ok     bool
	}{
		{"retry-after", http.StatusForbidden, gitHubHeader("Retry-After", "30"), "", 30 * time.Second, true},
		{"the reset", http.StatusTooManyRequests, gitHubHeader("X-RateLimit-Remaining", "0",
			"X-RateLimit-Reset", reset), "", 90 * time.Second, true},
		{"a past reset", http.StatusForbidden, gitHubHeader("X-RateLimit-Remaining", "0",
			"X-RateLimit-Reset", "1"), "", 0, true},
		{"a 429 stating neither", http.StatusTooManyRequests, gitHubHeader(), "", vendorwire.GitHubFloor, true},
		{"a 403 naming the limit", http.StatusForbidden, gitHubHeader(), limitBody, vendorwire.GitHubFloor, true},
		{"a plain 403", http.StatusForbidden, gitHubHeader(), `{"message":"Forbidden"}`, 0, false},
		{"a 403 not JSON", http.StatusForbidden, gitHubHeader(), "nope", 0, false},
		{"another vendor", http.StatusTooManyRequests, http.Header{}, limitBody, 0, false},
		{"another status", http.StatusNotFound, gitHubHeader(), limitBody, 0, false},
	}
	for _, c := range cases {
		wait, ok := vendorwire.GitHubWait(c.status, c.header, []byte(c.body), now)
		if wait != c.wait || ok != c.ok {
			t.Errorf("%s: got %s %v", c.name, wait, ok)
		}
	}
}

func TestAC17AllowedPassesOnlyAListedPairWithoutCaseAndAToolWithNoList(t *testing.T) {
	allowed := &connections.Allowed{
		Fields: []string{owner, repo}, Separator: "/",
		Values: []string{"octo-example/widgets"},
	}
	if err := vendorwire.Allowed(allowed, map[string]any{owner: "Octo-Example", repo: "Widgets"}); err != nil {
		t.Fatal(err)
	}
	err := vendorwire.Allowed(allowed, map[string]any{owner: "octo-example", repo: "secrets"})
	if !errors.Is(err, vendorwire.ErrNotListed) {
		t.Fatalf("an unlisted pair gave %v", err)
	}
	if vendorwire.Allowed(nil, map[string]any{}) != nil {
		t.Fatal("a tool with no list was refused")
	}
}
