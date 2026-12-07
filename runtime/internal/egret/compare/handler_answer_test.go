package compare

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/viewlink"
)

// refusedAs fails unless the view was refused with the status and code.
func refusedAs(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body refusal
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != status || body.Code != code ||
		body.Sentence != viewlink.CompareSentences()[code] {
		t.Fatalf("got %d %s, want %d %s with its sentence", rec.Code, rec.Body.String(), status, code)
	}
}

// @obligation AC-51
// TestAC51ACompareLinkServesTheProductionColumnAndLogsTheView proves a compare link bound to a viewer's passkey gets
// production's column beside the environment's, with the rows in words, and the view is logged with the person, the
// environment and the purpose and counted, with no setting value or link in the log.
func TestAC51ACompareLinkServesTheProductionColumnAndLogsTheView(t *testing.T) {
	f := newFixture(t)
	f.releases.live("production", 3, releaseWith(agentOf("support", 200, "refuse")))
	f.releases.live("staging", 4, releaseWith(agentOf("support", 500, "refuse", "refund")))
	answer := answerOf(t, f.post(t, "/_baori/v1/compare", f.linkOf("compare", "staging")))
	if answer.State != StateDiffers || len(answer.Columns) != 2 || answer.Columns[0].Title != "Production (release 3)" ||
		answer.Columns[1].Title != "staging (release 4)" || len(answer.Settings) == 0 || len(answer.Flows) == 0 {
		t.Fatalf("got %+v, want a differing comparison with production first", answer)
	}
	checkLogged(t, f, "compare", "refund")
}

// checkLogged fails unless the one answered view is logged by person and purpose, counted, and holds neither the
// content nor a link.
func checkLogged(t *testing.T, f *fixture, purpose, content string) {
	t.Helper()
	logs := f.logs.String()
	if !strings.Contains(logs, `"msg":"viewing link answered"`) || !strings.Contains(logs, `"purpose":"`+purpose+`"`) ||
		!strings.Contains(logs, person) || strings.Contains(logs, content) || strings.Contains(logs, "nonce-") {
		t.Fatalf("got log %s, want the view logged by person and purpose with no content", logs)
	}
	if f.options.View.Counts.Answered() != 1 {
		t.Fatalf("got %d answered, want 1", f.options.View.Counts.Answered())
	}
}

// @obligation AC-51
// TestAC51OnlyACompareLinkOpensTheComparison proves any other purpose is refused: names, samples and a link whose
// purpose is the retired changes purpose, and a compare link opens neither the names nor the samples route. A refused
// link is not spent.
func TestAC51OnlyACompareLinkOpensTheComparison(t *testing.T) {
	f := newFixture(t)
	f.releases.live("production", 1, releaseWith(agentOf("support", 200)))
	for _, purpose := range []string{"names", "samples"} {
		refusedAs(t, f.post(t, "/_baori/v1/compare", f.linkOf(purpose, "staging")), http.StatusBadRequest,
			chain.CodeViewLinkBad)
	}
	refusedAs(t, f.post(t, "/_baori/v1/compare", f.linkOf("changes", "staging")), http.StatusBadRequest,
		chain.CodeViewLinkPurposeRetired)
	link := f.linkOf("compare", "staging")
	answerOf(t, f.post(t, "/_baori/v1/compare", link))
	refusedAs(t, f.post(t, "/_baori/v1/compare", link), http.StatusGone, chain.CodeViewLinkUsed)
}

// @obligation AC-51
// TestAC51TheComparisonPageIsFramedByEgretAlone proves the compare page, its refusals and not-set-up state are framed
// by BAORI_EGRET_ORIGIN alone, with no CORS grant, and a server whose origin is not https frames nobody.
func TestAC51TheComparisonPageIsFramedByEgretAlone(t *testing.T) {
	f := newFixture(t)
	page := f.get(t, "/_baori/v1/compare")
	csp := page.Header().Get("Content-Security-Policy")
	if page.Code != http.StatusOK || !strings.Contains(csp, "frame-ancestors "+egretOrigin+";") ||
		page.Header().Get("X-Frame-Options") != "" || page.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("got %d %v, want a page framed by Egret alone", page.Code, page.Header())
	}
	refused := f.get(t, "/_baori/v1/compare?link=x")
	if refused.Code != http.StatusBadRequest || refused.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("got %d %v, want a refusal never framed", refused.Code, refused.Header())
	}
	f.options.View.EgretOrigin = "http://egret.example"
	notSet := NewHandler(f.options)
	rec := httptest.NewRecorder()
	notSet.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_baori/v1/compare", nil))
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("got %d %v, want not set up and framed by nobody", rec.Code, rec.Header())
	}
	f.options.View.EgretOrigin = egretOrigin
	f.options.Releases = nil
	rec = httptest.NewRecorder()
	NewHandler(f.options).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet,
		"/_baori/v1/compare", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d, want not set up with no releases to read", rec.Code)
	}
}

// @obligation AC-50
// TestAC50ProductionWithNothingLiveAndTwoSameEnvironmentsEndOnTheirSentences proves the three empty states: nothing is
// live in production, the environment has no release, and two identical releases are the same.
func TestAC50ProductionWithNothingLiveAndTwoSameEnvironmentsEndOnTheirSentences(t *testing.T) {
	f := newFixture(t)
	state := func(environment string) string {
		return answerOf(t, f.post(t, "/_baori/v1/compare", f.linkOf("compare", environment))).State
	}
	f.releases.live("staging", 1, releaseWith(agentOf("support", 200)))
	if got := state("staging"); got != StateNoProduction {
		t.Fatalf("got %s, want %s with nothing live in production", got, StateNoProduction)
	}
	f.releases.live("production", 1, releaseWith(agentOf("support", 200)))
	if got := state("staging"); got != StateSame {
		t.Fatalf("got %s, want %s for identical releases", got, StateSame)
	}
	f.releases.by["staging"] = nil
	if got := state("staging"); got != StateNoOther {
		t.Fatalf("got %s, want %s with no release to compare", got, StateNoOther)
	}
}

// @obligation AC-50
// TestAC50AProductionLinkComparesProductionNowWithTheReleaseBefore proves a link for production compares the release
// serving with the one before it, and says there is none when production has only one.
func TestAC50AProductionLinkComparesProductionNowWithTheReleaseBefore(t *testing.T) {
	f := newFixture(t)
	f.releases.live("production", 1, releaseWith(agentOf("support", 200)))
	got := answerOf(t, f.post(t, "/_baori/v1/compare", f.linkOf("compare", "production")))
	if got.State != StateNoOther {
		t.Fatalf("got %s, want %s with one production release", got.State, StateNoOther)
	}
	f.releases.live("production", 2, releaseWith(agentOf("support", 300)))
	got = answerOf(t, f.post(t, "/_baori/v1/compare", f.linkOf("compare", "production")))
	if got.State != StateDiffers || got.Columns[0].Title != "Production before (release 1)" ||
		got.Columns[1].Title != "Production now (release 2)" {
		t.Fatalf("got %+v, want release 1 as the reference and release 2 as now", got)
	}
}

// checkOneShowButton fails unless the page has the Show button alone: no confirm button and no inline script.
func checkOneShowButton(t *testing.T, body string) {
	t.Helper()
	if strings.Count(body, "<button") != 1 || !strings.Contains(body, ">Show</button>") ||
		strings.Contains(strings.ToLower(body), "confirm</button") || strings.Contains(body, "<script>") ||
		strings.Contains(body, "onclick") {
		t.Fatalf("got %s, want one Show button, no confirm button and no inline script", body)
	}
}

// @obligation AC-53
// TestAC53TheComparisonPageReusesTheShellAndAddsNoConfirmButton proves the page is the shell's page: the names page's
// footer, a full page, the one script and the one stylesheet, the Show button as its only button, no inline script and
// no confirm button of its own, and every fixed sentence.
func TestAC53TheComparisonPageReusesTheShellAndAddsNoConfirmButton(t *testing.T) {
	f := newFixture(t)
	body := f.get(t, "/_baori/v1/compare").Body.String()
	for _, want := range []string{
		"Baori by Eliyce", `class="page page-full"`, `data-kind="compare"`,
		`src="` + pages.StaticPrefix + pages.CompareScript, `href="` + pages.CompareStylePath + `"`,
		`data-view-path="/_baori/v1/compare"`, "Waiting for the link from Egret.", `data-header="Baori-View-Link"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("got %s, want %s", body, want)
		}
	}
	checkOneShowButton(t, body)
	for code, sentence := range viewlink.CompareSentences() {
		if !strings.Contains(body, `data-code="`+code+`"`) ||
			!strings.Contains(body, strings.ReplaceAll(sentence, "'", "&#39;")) {
			t.Fatalf("got %s, want the %s sentence", body, code)
		}
	}
}

// @obligation AC-54
// TestAC54TheFixedSentencesAreTheOnesTheRulingNames proves the sentences for the same state, nothing live in
// production, a setting still marked waiting and a used link are fixed text.
func TestAC54TheFixedSentencesAreTheOnesTheRulingNames(t *testing.T) {
	s := viewlink.CompareSentences()
	for code, want := range map[string]string{
		viewlink.CodeCompareSame:         "Both environments are the same.",
		viewlink.CodeCompareNoProduction: "Nothing is live in production yet",
		viewlink.CodeCompareWaiting:      "still marked waiting",
		chain.CodeViewLinkUsed:           "This link was used or has expired.",
	} {
		if !strings.Contains(s[code], want) {
			t.Fatalf("got %q for %s, want it to say %q", s[code], code, want)
		}
	}
}
