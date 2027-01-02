package pages

import (
	"bytes"
	"html/template"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// denyAll is the X-Frame-Options value of a page nobody may frame.
const denyAll = "DENY"

// @obligation EF-11
// @obligation AC-16
// TestEF11OnlyOneHTTPSOriginMayFrameTheNamesPage proves BAORI_EGRET_ORIGIN frames the names page only when it is one
// https origin: then that page alone sends frame-ancestors with the origin, drops X-Frame-Options and allows the
// passkey prompt for it. Every other value gives frame-ancestors 'none' and DENY with a start log line, and the Go
// live, widening and refusal pages keep 'none' and DENY whatever the setting.
func TestEF11OnlyOneHTTPSOriginMayFrameTheNamesPage(t *testing.T) {
	cases := map[string]bool{
		"https://egret.example": true, "https://egret.example:8443": true, "": false,
		"https://a.example https://b.example": false, "https://a.example,https://b.example": false, "*": false,
		"https://*.example": false, "https://egret.example/": false, "https://egret.example/view": false,
		"http://egret.example": false, "https://egret.example; frame-ancestors *": false,
		"https://egret.example;": false, "HTTPS://EGRET.EXAMPLE": false, "https://user@egret.example": false,
	}
	for value, framed := range cases {
		checkFrame(t, value, framed)
	}
	raw := httptest.NewRecorder()
	Render(raw, http.StatusOK, Page{Title: "Forged", FrameOrigin: "https://a.example *"})
	failIf(t, raw.Header().Get("X-Frame-Options") != denyAll, "got a page framed by an origin of the wrong shape")
	for _, rec := range shellPages(t) {
		failIf(t, !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") ||
			rec.Header().Get("X-Frame-Options") != denyAll || rec.Header().Get("Access-Control-Allow-Origin") != "",
			"got %v, want every other page refusing framing and no CORS grant", rec.Header())
	}
}

// checkFrame fails unless one BAORI_EGRET_ORIGIN value frames the names page exactly when framed, and logs a start line
// that does not echo the value when it does not.
func checkFrame(t *testing.T, value string, framed bool) {
	t.Helper()
	var logged bytes.Buffer
	origin, ok := FrameOrigin(value, slog.New(slog.NewTextHandler(&logged, nil)))
	failIf(t, ok != framed || (ok && origin != value) || (!ok && origin != ""), "%q: got %q, %v", value, origin, ok)
	failIf(t, !ok && !strings.Contains(logged.String(), "BAORI_EGRET_ORIGIN"), "%q: got no start log line", value)
	failIf(t, strings.Contains(logged.String(), "frame-ancestors *"), "%q: got the value echoed in the log", value)
	rec := httptest.NewRecorder()
	Render(rec, http.StatusOK, Page{Title: "See names", FrameOrigin: origin, Full: true})
	wantFramed(t, rec, value, framed)
	failIf(t, !strings.Contains(rec.Body.String(), `class="page page-full"`), "got the names page as a sheet")
}

// wantFramed fails unless the headers let the one origin frame the page exactly when framed.
func wantFramed(t *testing.T, rec *httptest.ResponseRecorder, value string, framed bool) {
	t.Helper()
	csp, deny := rec.Header().Get("Content-Security-Policy"), rec.Header().Get("X-Frame-Options")
	if framed {
		failIf(t, !strings.Contains(csp, "frame-ancestors "+value+";") || deny != "" ||
			rec.Header().Get("Permissions-Policy") != `publickey-credentials-get=(self "`+value+`")`,
			"%q: got %q, %q, %v, want the one origin framing the names page", value, csp, deny, rec.Header())
	} else {
		failIf(t, !strings.Contains(csp, "frame-ancestors 'none'") || deny != denyAll ||
			rec.Header().Get("Permissions-Policy") != "", "%q: got %q, %q, want no framing", value, csp, deny)
	}
}

// shellPages are the confirmation, refusal and done pages, which never name a frame origin.
func shellPages(t *testing.T) []*httptest.ResponseRecorder {
	t.Helper()
	page, refused, done := httptest.NewRecorder(), httptest.NewRecorder(), httptest.NewRecorder()
	Render(page, http.StatusOK, Page{Title: "Go live", Body: template.HTML("<p>x</p>")})
	Refused(refused, http.StatusConflict, "golive-not-waiting", "Release to production first.")
	Confirmed(done, "Release confirmed", "You confirmed this release.")
	return []*httptest.ResponseRecorder{page, refused, done}
}

// @obligation EF-10
// @obligation AC-14
// TestEF10TheConfirmedPageSaysDoneAndNamesTheCloseScript proves a confirmed page carries what changed, the done
// sentence as its role=status element, the close script by its hash, and the shell's refusal of framing.
func TestEF10TheConfirmedPageSaysDoneAndNamesTheCloseScript(t *testing.T) {
	rec := httptest.NewRecorder()
	Confirmed(rec, "Change confirmed", "The wider <policy> is in force.")
	body := checkShell(t, rec, http.StatusOK)
	hash, _ := ScriptHash(DoneScript)
	for _, want := range []string{
		"The wider &lt;policy&gt; is in force.", `role="status" data-done>` + DoneSentence,
		`<script src="` + StaticPrefix + DoneScript + `" integrity="` + hash + `">`,
	} {
		failIf(t, !strings.Contains(body, want), "got %s, want %q", body, want)
	}
}

// @obligation EF-10
// TestEF10OneNarrowBreakpointStacksTheAnswers proves the stylesheet has one breakpoint, below 40rem, that lays the
// page out as a full-width sheet with the answer buttons stacked full width and at least 44px tall, and the names
// page full.
func TestEF10OneNarrowBreakpointStacksTheAnswers(t *testing.T) {
	raw, err := os.ReadFile("page.css")
	css := string(raw)
	failIf(t, err != nil || strings.Count(css, "@media") != 1 || !strings.Contains(css, "@media (max-width: 40rem)"),
		"got %d breakpoints, want the one below 40rem", strings.Count(css, "@media"))
	_, narrow, _ := strings.Cut(css, "@media")
	for _, want := range []string{
		"justify-content: flex-end", "max-width: none", ".page-full", "flex-direction: column", "width: 100%",
		"min-height: calc(var(--space-7) - var(--space-1))",
	} {
		failIf(t, !strings.Contains(narrow, want), "got a breakpoint without %q", want)
	}
}
