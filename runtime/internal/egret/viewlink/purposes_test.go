package viewlink

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// comparing is a handler for the compare purpose over the fixture's seams, answering a fixed word.
func (f *fixture) comparing(answer Answerer) http.Handler {
	return NewPurposeHandler(f.opts, Spec{
		Purpose: PurposeCompare, PagePattern: chain.ComparePagePattern, Route: chain.CompareRoute(),
		Title: "Compare", Waiting: "Waiting.", Sentences: CompareSentences(), Answer: answer,
	})
}

func fixedAnswer(context.Context, Link, contract.TrustPolicy) (any, error) {
	return map[string]string{"said": "compared"}, nil
}

// postTo sends a view to a route of a handler.
func (f *fixture) postTo(
	t *testing.T, handler http.Handler, route string, link contract.ViewLink,
) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := f.request(t, route, link)
	handler.ServeHTTP(rec, req)
	return rec
}

// request is a POST to a route with the link in its header and a valid passkey answer.
func (f *fixture) request(t *testing.T, route string, link contract.ViewLink) *http.Request {
	t.Helper()
	raw := f.header(t, link)
	body, err := json.Marshal(f.assertion(t, link.Nonce, credential()))
	failIf(t, err != nil, "encoding a body: %v", err)
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, route, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(chain.ViewLinkHeader, raw)
	return r
}

// @obligation AC-51
// TestAC51ALinkOpensOnlyThePageOfItsOwnPurpose proves a link is read against the purpose its page serves: a compare
// link opens the compare page, and a names link, a samples link and a compare link on the names page are each
// view-link-bad, before the link is spent. A link for the retired changes purpose is refused on every page.
func TestAC51ALinkOpensOnlyThePageOfItsOwnPurpose(t *testing.T) {
	f := newFixture(t)
	compare := f.comparing(fixedAnswer)
	ok := f.postTo(t, compare, "/_baori/v1/compare", f.linkOf(PurposeCompare))
	failIf(t, ok.Code != http.StatusOK || !strings.Contains(ok.Body.String(), "compared"),
		"got %d %s, want the compare answer", ok.Code, ok.Body)
	for _, purpose := range []string{PurposeNames, PurposeSamples} {
		refusedWith(t, f.postTo(t, compare, "/_baori/v1/compare", f.linkOf(purpose)), http.StatusBadRequest,
			chain.CodeViewLinkBad)
	}
	refusedWith(t, f.view(t, f.linkOf(PurposeCompare)), http.StatusBadRequest, chain.CodeViewLinkBad)
	refusedWith(t, f.postTo(t, compare, "/_baori/v1/compare", f.linkOf(purposeRetired)), http.StatusBadRequest,
		chain.CodeViewLinkPurposeRetired)
	refusedWith(t, f.view(t, f.linkOf(purposeRetired)), http.StatusBadRequest, chain.CodeViewLinkPurposeRetired)
	again := f.linkOf(PurposeNames)
	answered(t, f.view(t, again))
	refusedWith(t, f.view(t, again), http.StatusGone, chain.CodeViewLinkUsed)
}

// @obligation AC-53
// TestAC53ThePurposeHandlerIsTheNamesPageHandlerWithAnotherAnswer proves a Spec with no Answer is not set up, the
// names page is unchanged by the purposes (its view path, no data-kind, no extra stylesheet and its own title), and a
// purpose page links the stylesheet and names its kind.
func TestAC53ThePurposeHandlerIsTheNamesPageHandlerWithAnotherAnswer(t *testing.T) {
	f := newFixture(t)
	notSet := f.comparing(nil)
	rec := httptest.NewRecorder()
	notSet.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_baori/v1/compare", nil))
	failIf(t, rec.Code != http.StatusServiceUnavailable, "got %d, want not set up with no answer", rec.Code)
	names := getPage(t, f).Body.String()
	failIf(t, !strings.Contains(names, `data-view-path="/_baori/v1/view"`) || strings.Contains(names, "data-kind") ||
		strings.Contains(names, "stylesheet\" href=\"/_baori/v1/pages/style/compare") ||
		!strings.Contains(names, "<h1>See names</h1>") || !strings.Contains(names, `src="/_baori/v1/pages/static/view.js"`),
		"got %s, want the names page as it was", names)
	pageRec := httptest.NewRecorder()
	f.comparing(fixedAnswer).ServeHTTP(pageRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet,
		"/_baori/v1/compare", nil))
	failIf(t, !strings.Contains(pageRec.Body.String(), "<h1>Compare</h1>"), "got %s, want the compare page",
		pageRec.Body)
}

// @obligation AC-54
// TestAC54TheComparisonAndSamplesSentencesAddToTheViewSentences proves the page sentences keep every view sentence,
// so a used or expired link reads the one closing sentence of the names page, and add their own states in plain words.
func TestAC54TheComparisonAndSamplesSentencesAddToTheViewSentences(t *testing.T) {
	for name, set := range map[string]map[string]string{"compare": CompareSentences(), "samples": SamplesSentences()} {
		for code, sentence := range Sentences() {
			if code == CodeOpenedAlone {
				continue
			}
			failIf(t, set[code] != sentence, "got %q for %s on %s, want the view sentence %q", set[code], code, name,
				sentence)
		}
		failIf(t, set[CodeOpenedAlone] == Sentences()[CodeOpenedAlone] || strings.Contains(set[CodeOpenedAlone], "names"),
			"got %q on %s, want its own opened-alone sentence", set[CodeOpenedAlone], name)
	}
	failIf(t, CompareSentences()[chain.CodeViewLinkUsed] != CompareSentences()[chain.CodeViewLinkExpired],
		"want a used and an expired link to read the same")
	failIf(t, !strings.Contains(CompareSentences()[CodeCompareNoOther], "no second release"), "want the no-other sentence")
}
