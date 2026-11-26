package viewlink

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// @obligation UE-29
// TestUE29AnswersTheNamesToAPolicyPersonAndLogsTheView proves AC-41: a valid header link with a passkey answer bound
// to its nonce from a person in the policy gets the people of the environment's people document, and the view is
// logged with the person id and time and counted, with no link value in the log.
func TestUE29AnswersTheNamesToAPolicyPersonAndLogsTheView(t *testing.T) {
	f := newFixture(t)
	link := f.linkOf(PurposeNames)
	header := f.header(t, link)
	answer := answered(t, f.post(t, header, "", f.assertion(t, link.Nonce, credential())))
	failIf(t, answer.Purpose != PurposeNames || len(answer.Names) != 1 || answer.Names[0] != "ana@acme.example",
		"got %+v, want the people document's names", answer)
	logs := f.logs.String()
	failIf(t, !strings.Contains(logs, `"msg":"viewing link answered"`) || !strings.Contains(logs, person) ||
		!strings.Contains(logs, `"at":"2026-11-26T10:00:00Z"`), "got log %s, want the person and time", logs)
	failIf(t, strings.Contains(logs, header) || strings.Contains(logs, link.Nonce) || strings.Contains(logs, "ana@"),
		"got log %s, want no link, nonce or name", logs)
	failIf(t, f.opts.Counts.Answered() != 1, "got %d answered, want 1", f.opts.Counts.Answered())
}

// @obligation UE-29
// TestUE29AnswersTheAIDiffForAChangesLink proves AC-41 for purpose changes: the AI mark and the diff from the diff
// source behind the same link, cut where the source cut it.
func TestUE29AnswersTheAIDiffForAChangesLink(t *testing.T) {
	f := newFixture(t)
	answer := answered(t, f.view(t, f.linkOf(PurposeChanges)))
	failIf(t, answer.ReleasesByAI != 2 || len(answer.Files) != 1 || answer.Files[0].Path != changedFile ||
		len(answer.Lines) != 2 || answer.Lines[1].Op != "+" || answer.TotalLines != 2 || answer.Cut,
		"got %+v, want the AI mark and diff", answer)
}

// @obligation UE-29
// TestUE29AnEnvironmentWithNoDiffOrPeopleDocumentAnswersNothingNamed proves an environment the policy names no people
// document for, one whose document the server does not hold, and one with no AI release answer empty, never failing.
func TestUE29AnEnvironmentWithNoDiffOrPeopleDocumentAnswersNothingNamed(t *testing.T) {
	for _, doc := range []string{"", "sha256:2222222222222222222222222222222222222222222222222222222222222222"} {
		f := newFixture(t)
		f.policies.current = policyWith(t, person, doc)
		answer := answered(t, f.view(t, f.linkOf(PurposeNames)))
		failIf(t, len(answer.Names) != 0, "got %+v for document %q, want no names", answer, doc)
	}
	f := newFixture(t)
	f.opts.Diffs = &seams.FakeDiffSource{}
	f.handler = NewHandler(f.opts)
	answer := answered(t, f.view(t, f.linkOf(PurposeChanges)))
	failIf(t, answer.ReleasesByAI != 0 || len(answer.Lines) != 0, "got %+v, want no AI changes", answer)
}

// @obligation UE-29
// TestUE29ALinkWorksOnceAlsoAfterARestart proves a used link is refused with view-link-used, and still after the
// connector restarts and reads its spent links again.
func TestUE29ALinkWorksOnceAlsoAfterARestart(t *testing.T) {
	f := newFixture(t)
	link := f.linkOf(PurposeNames)
	answered(t, f.view(t, link))
	refusedWith(t, f.view(t, link), http.StatusGone, chain.CodeViewLinkUsed)
	again, err := OpenSpent(f.opts.Spent.path, f.opts.Now)
	failIf(t, err != nil, "reopening spent links: %v", err)
	f.opts.Spent = again
	f.handler = NewHandler(f.opts)
	refusedWith(t, f.view(t, link), http.StatusGone, chain.CodeViewLinkUsed)
	failIf(t, f.opts.Counts.Refused()[chain.CodeViewLinkUsed] != 2, "got %v, want 2 used refusals counted",
		f.opts.Counts.Refused())
}

// @obligation UE-29
// TestUE29ALinkOverSixtySecondsIsRefused proves the time rules on the injected clock: 5 seconds past expiry still
// opens, 6 seconds past is view-link-expired, a link minted to live 61 seconds is view-link-expired, and one issued
// more than 5 seconds ahead of the server or expiring before it was issued is view-link-bad.
func TestUE29ALinkOverSixtySecondsIsRefused(t *testing.T) {
	f := newFixture(t)
	link := f.linkOf(PurposeNames)
	*f.at = begin().Add(MaxLife + Skew)
	answered(t, f.view(t, link))
	link.Nonce += "x"
	*f.at = begin().Add(MaxLife + Skew + time.Second)
	refusedWith(t, f.view(t, link), http.StatusGone, chain.CodeViewLinkExpired)
	*f.at = begin()
	long := f.linkOf(PurposeNames)
	long.ExpiresAt = contract.UtcTime(begin().Add(MaxLife + time.Second).Format(time.RFC3339))
	refusedWith(t, f.view(t, long), http.StatusGone, chain.CodeViewLinkExpired)
	ahead := f.linkOf(PurposeNames)
	ahead.IssuedAt = contract.UtcTime(begin().Add(Skew + time.Second).Format(time.RFC3339))
	ahead.ExpiresAt = contract.UtcTime(begin().Add(Skew + MaxLife).Format(time.RFC3339))
	refusedWith(t, f.view(t, ahead), http.StatusBadRequest, chain.CodeViewLinkBad)
	backwards := f.linkOf(PurposeNames)
	backwards.ExpiresAt = backwards.IssuedAt
	refusedWith(t, f.view(t, backwards), http.StatusBadRequest, chain.CodeViewLinkBad)
}

// @obligation UE-29
// TestUE29ALinkInTheQueryIsRefusedBeforeAnyPasskeyCheck proves AC-62: a view with anything in the address query is
// view-link-in-query before the passkey answer is checked, so its challenge stays unspent, and the link value is not
// written to the log. The page itself refuses an address with a query the same way.
func TestUE29ALinkInTheQueryIsRefusedBeforeAnyPasskeyCheck(t *testing.T) {
	f := newFixture(t)
	link := f.linkOf(PurposeNames)
	header := f.header(t, link)
	body := f.assertion(t, link.Nonce, credential())
	refusedWith(t, f.post(t, header, "link="+header, body), http.StatusBadRequest, chain.CodeViewLinkInQuery)
	failIf(t, strings.Contains(f.logs.String(), header), "got log %s, want no link value", f.logs.String())
	answered(t, f.post(t, header, "", body))
	page := httptest.NewRecorder()
	f.handler.ServeHTTP(page, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_baori/v1/view?link=x", nil))
	failIf(t, page.Code != http.StatusBadRequest || !strings.Contains(page.Body.String(), "A link in the page address"),
		"got %d %s, want the in-query refusal page", page.Code, page.Body.String())
	failIf(t, f.opts.Counts.Refused()[chain.CodeViewLinkInQuery] != 2, "got %v, want both counted",
		f.opts.Counts.Refused())
}

// @obligation UE-29
// TestUE29APersonOutsideTheCurrentPolicyIsRefused proves AC-41: a link for a person who holds no key of the current
// policy, or with no current policy at all, is view-person-not-in-policy.
func TestUE29APersonOutsideTheCurrentPolicyIsRefused(t *testing.T) {
	f := newFixture(t)
	link := f.linkOf(PurposeNames)
	link.Person = stranger
	refusedWith(t, f.post(t, f.header(t, link), "", f.assertion(t, link.Nonce, otherCredential())), http.StatusForbidden,
		chain.CodeViewPersonNotInPolicy)
	f.policies.current = nil
	refusedWith(t, f.view(t, f.linkOf(PurposeChanges)), http.StatusForbidden, chain.CodeViewPersonNotInPolicy)
}

// @obligation UE-29
// TestUE29APasskeyNotRegisteredOrOfAnotherPersonIsRefused proves AC-41: an unregistered credential is
// passkey-not-registered, another policy person's passkey and a challenge bound to another nonce are passkey-refused,
// and a spent challenge is passkey-challenge-spent.
func TestUE29APasskeyNotRegisteredOrOfAnotherPersonIsRefused(t *testing.T) {
	f := newFixture(t)
	link := f.linkOf(PurposeNames)
	refusedWith(t, f.post(t, f.header(t, link), "", f.assertion(t, link.Nonce, []byte("nobody"))), http.StatusForbidden,
		chain.CodePasskeyNotRegistered)
	link = f.linkOf(PurposeChanges)
	refusedWith(t, f.post(t, f.header(t, link), "", f.assertion(t, link.Nonce, otherCredential())), http.StatusForbidden,
		chain.CodePasskeyRefused)
	link.Nonce += "y"
	refusedWith(t, f.post(t, f.header(t, link), "", f.assertion(t, "another-nonce-0000000000", credential())),
		http.StatusForbidden, chain.CodePasskeyRefused)
	spent := f.assertion(t, "spent-nonce-000000000000000", credential())
	_, _ = f.passkeys.Verify(t.Context(), seams.PurposeView, "spent-nonce-000000000000000", f.toAssertion(t, spent))
	link.Nonce += "z"
	refusedWith(t, f.post(t, f.header(t, link), "", spent), http.StatusConflict, chain.CodePasskeyChallengeSpent)
}

// toAssertion reads an assertion body as the verifier takes it.
func (f *fixture) toAssertion(t *testing.T, body assertionBody) seams.Assertion {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(
		`{"challenge_id":"`+body.ChallengeID+`","credential_id":"`+body.CredentialID+`","client_data_json":"`+
			body.ClientDataJSON+`","authenticator_data":"`+body.AuthenticatorData+`","signature":"`+body.Signature+`"}`))
	a, err := readAssertion(r)
	failIf(t, err != nil, "reading an assertion: %v", err)
	return a
}

// @obligation UE-29
// TestUE29ALinkNotMadeByEgretForThisServerIsRefused proves a link that is not under Egret's statement key, missing,
// not base64url, for another server, project or environment, of another purpose or with a field the schema does not
// name is view-link-bad.
func TestUE29ALinkNotMadeByEgretForThisServerIsRefused(t *testing.T) {
	f := newFixture(t)
	other := newFixture(t)
	body := f.assertion(t, "unused-nonce-00000000000000", credential())
	refusedWith(t, f.post(t, other.header(t, f.linkOf(PurposeNames)), "", body), http.StatusBadRequest,
		chain.CodeViewLinkBad)
	refusedWith(t, f.post(t, "", "", body), http.StatusBadRequest, chain.CodeViewLinkBad)
	refusedWith(t, f.post(t, "not base64!", "", body), http.StatusBadRequest, chain.CodeViewLinkBad)
	for _, change := range []func(*contract.ViewLink){
		func(l *contract.ViewLink) { l.Audience.Server = "srv-2" },
		func(l *contract.ViewLink) { l.Purpose = "everything" },
		func(l *contract.ViewLink) { l.IssuedAt = "yesterday" },
		func(l *contract.ViewLink) { l.ExpiresAt = "tomorrow" },
	} {
		link := f.linkOf(PurposeNames)
		change(&link)
		refusedWith(t, f.post(t, f.header(t, link), "", body), http.StatusBadRequest, chain.CodeViewLinkBad)
	}
	extra := map[string]any{
		"nonce": "nonce-extra-000000000000000", "person": person, "environment": environment,
		"purpose": PurposeNames, "audience": map[string]string{"project": project, "server": server},
		"issued_at": "2026-11-26T10:00:00Z", "expires_at": "2026-11-26T10:01:00Z", "release_digest": "x",
	}
	refusedWith(t, f.post(t, f.header(t, extra), "", body), http.StatusBadRequest, chain.CodeViewLinkBad)
	for i, change := range []func(*contract.ViewLink){
		func(l *contract.ViewLink) { l.Audience.Project = "other" },
		func(l *contract.ViewLink) { l.Environment = "production" },
	} {
		link := f.linkOf(PurposeNames)
		link.Nonce += strings.Repeat("q", i+1)
		change(&link)
		refusedWith(t, f.view(t, link), http.StatusBadRequest, chain.CodeViewLinkBad)
	}
	f.opts.Keys = func(context.Context) ([]dsse.Key, error) { return nil, nil }
	f.handler = NewHandler(f.opts)
	refusedWith(t, f.view(t, f.linkOf(PurposeChanges)), http.StatusBadRequest, chain.CodeViewLinkBad)
}

// @obligation UE-29
// TestUE29APasskeyAnswerThatDoesNotReadIsRefused proves a body that is not the assertion JSON, has a field missing or
// not base64url, or is over the page body limit is refused before the link is spent.
func TestUE29APasskeyAnswerThatDoesNotReadIsRefused(t *testing.T) {
	f := newFixture(t)
	link := f.linkOf(PurposeNames)
	header := f.header(t, link)
	good := f.assertion(t, link.Nonce, credential())
	noChallenge := good
	noChallenge.ChallengeID = ""
	notBase64 := good
	notBase64.Signature = "***"
	for _, body := range []any{"text", map[string]string{"other": "x"}, noChallenge, notBase64} {
		refusedWith(t, f.post(t, header, "", body), http.StatusForbidden, chain.CodePasskeyRefused)
	}
	big := good
	big.Signature = strings.Repeat("A", int(chain.PageMaxBody))
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/_baori/v1/view", strings.NewReader(
		`{"signature":"`+big.Signature+`"}`))
	r.Header.Set(chain.ViewLinkHeader, header)
	r.ContentLength = -1
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, r)
	refusedWith(t, rec, http.StatusRequestEntityTooLarge, chain.CodeBodyTooLarge)
	answered(t, f.post(t, header, "", good))
}

// @obligation UE-29
// TestUE29AViewThatCannotFinishIsAFailureNamingNoDetail proves a store, key or diff failure answers 500 failed with
// its sentence, logs the error and counts the refusal.
func TestUE29AViewThatCannotFinishIsAFailureNamingNoDetail(t *testing.T) {
	down := errors.New("down")
	for name, change := range map[string]func(*fixture){
		"keys":     func(f *fixture) { f.opts.Keys = func(context.Context) ([]dsse.Key, error) { return nil, down } },
		"policies": func(f *fixture) { f.policies.err = down },
		"policy":   func(f *fixture) { f.policies.current = []byte("not json") },
		"people":   func(f *fixture) { f.opts.People = failingPeople{} },
		"mark":     func(f *fixture) { f.opts.Diffs = &failingDiffs{markErr: down} },
		"diff":     func(f *fixture) { f.opts.Diffs = &failingDiffs{diffErr: down} },
		"spent": func(f *fixture) {
			f.opts.Spent = &SpentLinks{
				path: filepath.Join(f.opts.Spent.path, "missing", "x"), now: f.opts.Now,
				held: map[string]time.Time{},
			}
		},
	} {
		f := newFixture(t)
		change(f)
		f.handler = NewHandler(f.opts)
		purpose := PurposeNames
		if name == "mark" || name == "diff" {
			purpose = PurposeChanges
		}
		refusedWith(t, f.view(t, f.linkOf(purpose)), http.StatusInternalServerError, CodeFailed)
		failIf(t, !strings.Contains(f.logs.String(), "could not finish") || f.opts.Counts.Refused()[CodeFailed] != 1,
			"%s: got log %s, want the failure logged and counted", name, f.logs.String())
	}
}

// @obligation UE-29
// TestUE29AHandlerMissingASeamAnswersNotSetUp proves a handler with a seam missing or an Egret origin that is not a
// bare https origin answers every request with the view-not-set-up page through the shell.
func TestUE29AHandlerMissingASeamAnswersNotSetUp(t *testing.T) {
	for i, change := range []func(*Options){
		func(o *Options) { o.Passkeys = nil },
		func(o *Options) { o.EgretOrigin = "http://egret.example" },
		func(o *Options) { o.EgretOrigin = "https://egret.example/path" },
		func(o *Options) { o.EgretOrigin = "::" },
		func(o *Options) { o.Server = "" },
	} {
		f := newFixture(t)
		change(&f.opts)
		if i == 0 {
			f.opts.Log = nil
		}
		handler := NewHandler(f.opts)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_baori/v1/view", nil))
		failIf(t, rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "Baori by Eliyce") ||
			!strings.Contains(rec.Body.String(), "not set up for viewing links"), "got %d %s, want not set up", rec.Code,
			rec.Body.String())
	}
	f := newFixture(t)
	f.opts.Now, f.opts.Counts = nil, nil
	rec := httptest.NewRecorder()
	NewHandler(f.opts).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/_baori/v1/view", nil))
	failIf(t, rec.Code != http.StatusServiceUnavailable, "got %d, want not set up with no clock", rec.Code)
}
