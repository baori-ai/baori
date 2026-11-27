package viewlink

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// getPage fetches the view page.
func getPage(t *testing.T, f *fixture) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_baori/v1/view", nil))
	return rec
}

// @obligation UE-29
// TestUE29TheViewPageWaitsForEgretThroughTheShell proves the view page renders through the page shell with the
// footer "Baori by Eliyce", frame-ancestors 'none', DENY and no-store, names the pinned Egret origin, the
// Baori-View-Link header and the challenge route, starts in its waiting state and carries every plain sentence.
func TestUE29TheViewPageWaitsForEgretThroughTheShell(t *testing.T) {
	f := newFixture(t)
	rec := getPage(t, f)
	body := rec.Body.String()
	failIf(t, rec.Code != http.StatusOK || !strings.Contains(body, "Baori by Eliyce"), "got %d %s, want the page",
		rec.Code, body)
	failIf(t, !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") ||
		rec.Header().Get("X-Frame-Options") != "DENY" || rec.Header().Get("Cache-Control") != "no-store",
		"got headers %v, want the shell's", rec.Header())
	for _, want := range []string{
		`data-egret-origin="https://egret.example"`, `data-header="Baori-View-Link"`,
		`data-challenge="/_baori/v1/passkeys/challenge"`, "Waiting for the link from Egret.",
	} {
		failIf(t, !strings.Contains(body, want), "got %s, want %s", body, want)
	}
	for code, sentence := range Sentences() {
		failIf(t, !strings.Contains(body, `data-code="`+code+`"`) ||
			!strings.Contains(body, strings.ReplaceAll(sentence, "'", "&#39;")), "got %s, want the %s sentence", body, code)
	}
}

// @obligation UE-29
// TestUE29EachRefusalOfTheViewHasItsOwnPlainSentence proves AC-64: an expired or used link, a person not in the
// policy, a cancelled passkey and a page opened without Egret each have their own plain sentence, and a code the page
// does not know reads the failed sentence.
func TestUE29EachRefusalOfTheViewHasItsOwnPlainSentence(t *testing.T) {
	want := map[string]string{
		"view-link-used":            "This link was used or has expired. Ask Egret for a new one.",
		"view-link-expired":         "This link was used or has expired. Ask Egret for a new one.",
		"view-person-not-in-policy": "You are not in this server's current trust policy",
		CodePasskeyCancelled:        "Passkey cancelled. Nothing was shown.",
		CodeOpenedAlone:             "Open this from Egret.",
	}
	seen := map[string]string{}
	for code, prefix := range want {
		got := sentenceOf(code)
		failIf(t, !strings.HasPrefix(got, prefix) || strings.Contains(got, "\u2014"), "got %q for %s, want %q", got, code,
			prefix)
		if other, ok := seen[got]; ok && got != want["view-link-used"] {
			t.Fatalf("got the same sentence for %s and %s, want each its own", code, other)
		}
		seen[got] = code
	}
	failIf(t, sentenceOf("no-such-code") != Sentences()[CodeFailed], "got %q, want the failed sentence",
		sentenceOf("no-such-code"))
}

// @obligation UE-29
// TestUE29TheViewScriptTakesTheLinkOnlyFromThePinnedEgretOrigin proves AC-42 on the script the page names: a message
// is ignored unless its origin is the pinned Egret origin and its source the window that opened the page, every
// postMessage names that origin as its targetOrigin and never "*", the link goes only in the header named on the page
// and never in an address, and the script opens no frame and writes no HTML.
func TestUE29TheViewScriptTakesTheLinkOnlyFromThePinnedEgretOrigin(t *testing.T) {
	script := string(ViewScript())
	for _, want := range []string{
		"const origin = view.dataset.egretOrigin",
		"if (event.origin !== origin || event.source !== window.opener || link !== null) return",
		"window.opener.postMessage(message, origin)",
		"[view.dataset.header]: link",
		"refuse('opened-without-egret')",
		"refuse('passkey-cancelled')",
		"binding: nonce",
	} {
		failIf(t, !strings.Contains(script, want), "got a script without %q", want)
	}
	for _, banned := range []*regexp.Regexp{
		regexp.MustCompile(`postMessage\([^)]*['"]\*['"]`), regexp.MustCompile(`(?i)iframe|<frame|createElement\('i?frame`),
		regexp.MustCompile(`innerHTML|outerHTML|insertAdjacentHTML|document\.write`),
		regexp.MustCompile(`location\.(search|href)|URLSearchParams|\?link=`), regexp.MustCompile(`\beval\(`),
	} {
		failIf(t, banned.MatchString(script), "got a script matching %s", banned)
	}
	failIf(t, strings.Count(script, "postMessage(") != 1, "got %d postMessage calls, want only the one in tell",
		strings.Count(script, "postMessage("))
}

// @obligation UE-29
// TestUE29ThePageShellCarriesTheViewScriptUnchanged proves the view script has one copy, in pages/static, which the
// page names by its sha256, and none is left in this package.
func TestUE29ThePageShellCarriesTheViewScriptUnchanged(t *testing.T) {
	shell, err := os.ReadFile(filepath.Join("..", "pages", "static", ScriptName))
	failIf(t, err != nil, "reading pages/static/view.js: %v", err)
	_, err = os.Stat(filepath.Join("static", ScriptName))
	failIf(t, err == nil, "got a second copy of the view script in viewlink/static, want one in pages/static")
	failIf(t, !bytes.Equal(shell, ViewScript()), "got pages/static/view.js unlike the script the page names")
	failIf(t, Script() != ScriptName, "got script %q, want %s", Script(), ScriptName)
	body := getPage(t, newFixture(t)).Body.String()
	failIf(t, !strings.Contains(body, `<script src="/_baori/v1/pages/static/view.js"`), "got %s, want the script", body)
}
