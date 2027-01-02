package passkey

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

func (r *rig) handler() http.Handler {
	return NewHandler(HandlerOptions{Verifier: r.v, Limiter: chain.NewLimiter(r.clock)})
}

func serve(h http.Handler, method, target, contentType, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, target, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	answer := httptest.NewRecorder()
	h.ServeHTTP(answer, req)
	return answer
}

const (
	formType = "application/x-www-form-urlencoded"
	jsonType = "application/json"
)

func b64(raw []byte) string { return base64.RawURLEncoding.EncodeToString(raw) }

// askChallenge asks the challenge route and decodes the challenge it answers.
func askChallenge(t *testing.T, h http.Handler, purpose seams.Purpose, binding string) seams.Challenge {
	t.Helper()
	answer := serve(h, http.MethodPost, chainPath(chain.ChallengePattern), jsonType,
		`{"purpose":"`+string(purpose)+`","binding":"`+binding+`"}`)
	return challengeOf(t, answer, purpose, binding)
}

// enrolChallenge asks the challenge route for an enrol challenge with a code it accepts.
func enrolChallenge(t *testing.T, h http.Handler, code string) seams.Challenge {
	t.Helper()
	return challengeOf(t, askEnrol(h, code), PurposeEnrol, "")
}

// challengeOf decodes the challenge the route answered.
func challengeOf(t *testing.T, answer *httptest.ResponseRecorder, purpose seams.Purpose,
	binding string,
) seams.Challenge {
	t.Helper()
	var got challengeAnswer
	if answer.Code != http.StatusOK || json.Unmarshal(answer.Body.Bytes(), &got) != nil {
		t.Fatalf("got %d %s, want a challenge", answer.Code, answer.Body)
	}
	raw, _ := base64.RawURLEncoding.DecodeString(got.Challenge)
	return seams.Challenge{ID: got.ID, Bytes: raw, Purpose: purpose, Binding: binding, RPID: got.RPID}
}

func chainPath(pattern string) string {
	_, path, _ := strings.Cut(pattern, " ")
	return path
}

// @obligation UE-24
// @obligation UE-28
// TestUE24TheEnrolPageRegistersAPasskeyWithACode proves the enrol page renders through the shell with its footer,
// a filled enrol form registers the passkey with 201, and the passkey then answers a challenge from the route.
func TestUE24TheEnrolPageRegistersAPasskeyWithACode(t *testing.T) {
	r := newRig(t)
	h := r.handler()
	page := serve(h, http.MethodGet, chainPath(chain.PasskeyEnrolPage), "", "")
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), pages.Footer) ||
		!strings.Contains(page.Body.String(), `data-passkey="enrol"`) {
		t.Fatalf("got %d %s, want the enrol page", page.Code, page.Body)
	}
	code, _ := IssueCode(r.dir, personA, r.clock.now)
	a := newAuthenticator(t)
	reg := a.register(enrolChallenge(t, h, code))
	form := url.Values{
		FieldCode: {code}, FieldChallenge: {reg.ChallengeID}, FieldCredential: {b64(reg.CredentialID)},
		FieldClientData: {b64(reg.ClientDataJSON)}, FieldAttestation: {b64(reg.AttestationObject)},
	}
	added := serve(h, http.MethodPost, chainPath(chain.PasskeyEnrolPattern), formType, form.Encode())
	if added.Code != http.StatusCreated || !strings.Contains(added.Body.String(), "Passkey added") {
		t.Fatalf("got %d %s, want the passkey added", added.Code, added.Body)
	}
	again := serve(h, http.MethodPost, chainPath(chain.PasskeyEnrolPattern), formType, form.Encode())
	if again.Code != http.StatusForbidden || !strings.Contains(again.Body.String(), `data-code="passkey-enrol-code"`) {
		t.Fatalf("got %d %s, want the used code refused", again.Code, again.Body)
	}
	c := askChallenge(t, h, seams.PurposeGoLive, digestA)
	if person, err := r.v.Verify(t.Context(), seams.PurposeGoLive, digestA, a.assert(c)); err != nil ||
		person != personA {
		t.Fatalf("got %q, %v, want the new passkey to answer", person, err)
	}
}

// @obligation UE-24
// TestUE24TheEnrolRouteRefusesABadForm proves a form with a field missing is passkey-refused and a second passkey for
// the same person is its own refusal page.
func TestUE24TheEnrolRouteRefusesABadForm(t *testing.T) {
	r := newRig(t)
	h := r.handler()
	missing := serve(h, http.MethodPost, chainPath(chain.PasskeyEnrolPattern), formType, "code=x&challenge_id=y")
	if missing.Code != http.StatusBadRequest || !strings.Contains(missing.Body.String(), "passkey-refused") {
		t.Fatalf("got %d %s, want passkey-refused", missing.Code, missing.Body)
	}
	r.enrol(personA)
	code, _ := IssueCode(r.dir, personA, r.clock.now)
	reg := newAuthenticator(t).register(r.challenge(PurposeEnrol, ""))
	form := url.Values{
		FieldCode: {code}, FieldChallenge: {reg.ChallengeID}, FieldCredential: {b64(reg.CredentialID)},
		FieldClientData: {b64(reg.ClientDataJSON)}, FieldAttestation: {b64(reg.AttestationObject)},
	}
	twice := serve(h, http.MethodPost, chainPath(chain.PasskeyEnrolPattern), formType, form.Encode())
	if twice.Code != http.StatusConflict || !strings.Contains(twice.Body.String(), "passkey-registered") {
		t.Fatalf("got %d %s, want the second passkey refused", twice.Code, twice.Body)
	}
	big := serve(h, http.MethodPost, chainPath(chain.PasskeyEnrolPattern), formType,
		"challenge_id=a&credential_id="+strings.Repeat("A", int(chain.PageMaxBody)))
	if big.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("got %d, want body-too-large", big.Code)
	}
}

// @obligation UE-24
// TestUE24TheChallengeRouteRefusesWhatItDoesNotKnow proves the challenge route takes JSON only, a known purpose and a
// short binding.
func TestUE24TheChallengeRouteRefusesWhatItDoesNotKnow(t *testing.T) {
	h := newRig(t).handler()
	for name, c := range map[string][2]string{
		"text":            {"text/plain", `{"purpose":"show","binding":""}`},
		"unknown purpose": {jsonType, `{"purpose":"admin","binding":""}`},
		"long binding":    {jsonType, `{"purpose":"show","binding":"` + strings.Repeat("a", 129) + `"}`},
		"extra field":     {jsonType, `{"purpose":"show","binding":"","x":1}`},
		"too large":       {jsonType, `{"purpose":"show","binding":"` + strings.Repeat("a", 20000) + `"}`},
	} {
		answer := serve(h, http.MethodPost, chainPath(chain.ChallengePattern), c[0], c[1])
		if answer.Code < 400 {
			t.Fatalf("%s: got %d, want a refusal", name, answer.Code)
		}
	}
}

// @obligation UE-24
// TestUE24PastTheAttemptLimitTheRouteRefuses proves the passkey routes sit behind the per-caller limiter: the seventh
// try in a minute is too-many-uploads.
func TestUE24PastTheAttemptLimitTheRouteRefuses(t *testing.T) {
	h := newRig(t).handler()
	var last *httptest.ResponseRecorder
	for range chain.UploadsPerMinute + 1 {
		last = serve(h, http.MethodPost, chainPath(chain.ChallengePattern), jsonType,
			`{"purpose":"show","binding":""}`)
	}
	if last.Code != http.StatusTooManyRequests || !strings.Contains(last.Body.String(), chain.CodeTooManyUploads) {
		t.Fatalf("got %d %s, want too-many-uploads", last.Code, last.Body)
	}
}

// @obligation UE-24
// TestUE24AssertionOfReadsAPostedForm proves a page reads a posted assertion and refuses a form posted from another
// site with no passkey fields.
func TestUE24AssertionOfReadsAPostedForm(t *testing.T) {
	r := newRig(t)
	a := r.enrol(personA)
	assertion := a.assert(r.challenge(seams.PurposeGoLive, digestA))
	form := url.Values{
		FieldChallenge: {assertion.ChallengeID}, FieldCredential: {b64(assertion.CredentialID)},
		FieldClientData: {b64(assertion.ClientDataJSON)}, FieldAuthenticatorData: {b64(assertion.AuthenticatorData)},
		FieldSignature: {b64(assertion.Signature)},
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", formType)
	got, err := AssertionOf(req)
	if err != nil || got.ChallengeID != assertion.ChallengeID || string(got.Signature) != string(assertion.Signature) {
		t.Fatalf("got %+v, %v, want the assertion", got, err)
	}
	cross := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/",
		strings.NewReader("digest="+digestA))
	cross.Header.Set("Content-Type", formType)
	if _, err := AssertionOf(cross); codeOf(err) != chain.CodePasskeyRefused {
		t.Fatalf("got %v, want passkey-refused", err)
	}
}

// TestPageHelpersRenderAndRefuse proves a form renders escaped, a template that fails renders nothing and an error
// with no code is a 500 page that names no detail.
func TestPageHelpersRenderAndRefuse(t *testing.T) {
	html := Form{Action: "/x", Purpose: seams.PurposeShow, Binding: `"><b>`, Digest: digestA, Label: "See"}.HTML()
	if strings.Contains(string(html), "<b>") || !strings.Contains(string(html), `data-purpose="show"`) {
		t.Fatalf("got %s, want an escaped form", html)
	}
	broken := template.Must(template.New("broken").Parse(`{{.Missing}}`))
	if got := Render(broken, 1); got != "" {
		t.Fatalf("got %q from a failing template", got)
	}
	answer := httptest.NewRecorder()
	Refused(answer, chain.GoLiveRoute(), errors.New("disk detail"))
	if answer.Code != http.StatusInternalServerError || strings.Contains(answer.Body.String(), "disk detail") ||
		!strings.Contains(answer.Body.String(), pages.Footer) {
		t.Fatalf("got %d %s, want a 500 page with no detail", answer.Code, answer.Body)
	}
	if Script() != "" && Script() != ScriptName {
		t.Fatalf("got the script %q", Script())
	}
}
