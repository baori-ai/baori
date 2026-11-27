package golive

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// stripe is a service the fixture releases reach.
const stripe = "Stripe"

// twoSigners are the facts of a release signed by one person and approved by another, reaching two services.
func twoSigners(at time.Time) Facts {
	return Facts{
		Signers: []Signer{
			{Name: "Ada <Lovelace>", Role: "Signed the release", At: at.Add(-time.Hour)},
			{Name: "Grace Hopper", Role: "Approved for production", At: at},
		},
		Services: []string{stripe, "Postgres"},
	}
}

// mainOf is the main element of a page, the part the golden file holds.
func mainOf(body string) string {
	start, end := strings.Index(body, "<main"), strings.Index(body, "</main>")
	if start < 0 || end < 0 {
		return body
	}
	return body[start : end+len("</main>")]
}

// @obligation EF-09
// @obligation AC-13
// TestEF09TheGoLivePageShowsDigestEnvironmentSignersAndReach proves the Go live page of a release with two signers
// and a set reach holds the digest, the environment, each signer with role and time, the reach sentence and the new
// copy as rows of the one list, escaped, with no key id, and refuses framing. The main element equals the golden page.
func TestEF09TheGoLivePageShowsDigestEnvironmentSignersAndReach(t *testing.T) {
	r := newRig(t)
	answer := r.get(digestA)
	body := answer.Body.String()
	wantPage(t, answer, http.StatusOK,
		"<dt>Signed the release</dt><dd>Ada &lt;Lovelace&gt;, 26 November 2026 at 08:00 UTC",
		"<dt>Approved for production</dt><dd>Grace Hopper, 26 November 2026 at 09:00 UTC",
		"<dt>Reach</dt><dd>In production this release can reach Stripe and Postgres.</dd>",
		"This page shows the release, who signed it and what it can reach. It does not say a full review ran.")
	if strings.Count(body, "sha256:") != strings.Count(body, digestA) || strings.Contains(body, "key_id") {
		t.Fatalf("got %s, want no key id on the page", body)
	}
	if !strings.Contains(answer.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") ||
		answer.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("got %v, want the Go live page refusing framing", answer.Header())
	}
	golden := filepath.Join("testdata", "page.golden.html")
	if os.Getenv("BAORI_UPDATE_GOLDEN") == "1" { // rewrite testdata/page.golden.html instead of checking it
		_ = os.MkdirAll("testdata", 0o750)
		if err := os.WriteFile(golden, []byte(mainOf(body)+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden) //nolint:gosec // a fixed file of this package
	if err != nil || strings.TrimSpace(string(want)) != mainOf(body) {
		t.Fatalf("got %s, want the golden page %s (%v)", mainOf(body), want, err)
	}
}

// @obligation EF-09
// TestEF09TheReachReadsAsOnePlainSentence proves the reach sentence for none, one and many services, and that a fact
// that cannot be read refuses the page rather than show it without its signers.
func TestEF09TheReachReadsAsOnePlainSentence(t *testing.T) {
	for want, services := range map[string][]string{
		"In production this release can reach no outside service.":         nil,
		"In production this release can reach Stripe.":                     {"Stripe"},
		"In production this release can reach Stripe, Postgres and Slack.": {"Stripe", "Postgres", "Slack"},
	} {
		if got := ReachSentence(production, services); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	r := newRig(t)
	r.h = NewHandler(Options{
		Confirmations: r.store, Passkeys: r.passkeys, Now: r.clock.Now, Limiter: chain.NewLimiter(r.clock),
		Facts: func(context.Context, string) (Facts, error) { return Facts{}, errors.New("disk") },
	})
	wantPage(t, r.get(digestA), http.StatusInternalServerError, `data-code="failed"`)
	r.h = NewHandler(Options{
		Confirmations: r.store, Passkeys: r.passkeys, Now: r.clock.Now, Limiter: chain.NewLimiter(r.clock),
	})
	if body := r.get(digestA).Body.String(); strings.Contains(body, "<dt>Reach</dt>") || !strings.Contains(body, digestA) {
		t.Fatalf("got %s, want the digest and environment alone with no facts bound", body)
	}
}

// @obligation EF-08
// @obligation AC-9
// TestEF08TheOldChangesPathAnswersNotFound proves the Go live page carries no AI mark or See changes, and the old
// changes path answers 404 to a GET and a POST.
func TestEF08TheOldChangesPathAnswersNotFound(t *testing.T) {
	r := newRig(t)
	body := r.get(digestA).Body.String()
	if strings.Contains(body, "data-ai-mark") || strings.Contains(body, "See changes") ||
		strings.Contains(body, `data-purpose="show"`) {
		t.Fatalf("got %s, want no AI mark and no See changes", body)
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		answer := httptest.NewRecorder()
		r.h.ServeHTTP(answer, httptest.NewRequestWithContext(t.Context(), method,
			"/_baori/v1/go-live/"+digestA+"/changes", nil))
		if answer.Code != http.StatusNotFound {
			t.Fatalf("got %d for %s on the old changes path, want 404", answer.Code, method)
		}
	}
}
