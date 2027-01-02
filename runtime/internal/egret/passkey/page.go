package passkey

import (
	"bytes"
	"encoding/base64"
	"errors"
	"html/template"
	"log/slog"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// ScriptName is the page script under pages/static that asks the browser for the passkey, fills the hidden fields of
// a passkey form and sends it.
const ScriptName = "passkey.js"

// Script is the script a passkey page names: ScriptName once the page shell carries it, and none before, so the page
// still renders and says the passkey cannot be asked yet.
func Script() string {
	if _, ok := pages.ScriptHash(ScriptName); ok {
		return ScriptName
	}
	return ""
}

// The form fields a passkey form sends: the challenge it answers and the assertion, each base64url.
const (
	FieldChallenge         = "challenge_id"
	FieldCredential        = "credential_id" //nolint:gosec // a form field name, not a credential
	FieldClientData        = "client_data_json"
	FieldAuthenticatorData = "authenticator_data"
	FieldSignature         = "signature"
	FieldAttestation       = "attestation_object"
	FieldDigest            = "digest"
	FieldCode              = "code"
)

// errForm is a passkey form with a field missing or not base64url.
var errForm = errors.New("passkey: the form is missing a passkey field")

// AssertionOf reads the assertion of a posted passkey form. A form with a field missing or not base64url, such as a
// form posted from another site, is passkey-refused before anything is checked.
func AssertionOf(r *http.Request) (seams.Assertion, error) {
	fields := []string{FieldCredential, FieldClientData, FieldAuthenticatorData, FieldSignature}
	values, err := decoded(r, fields)
	if err != nil {
		return seams.Assertion{}, chain.Refuse(chain.CodePasskeyRefused)
	}
	return seams.Assertion{
		ChallengeID: r.PostFormValue(FieldChallenge), CredentialID: values[0], ClientDataJSON: values[1],
		AuthenticatorData: values[2], Signature: values[3],
	}, nil
}

func decoded(r *http.Request, fields []string) ([][]byte, error) {
	if r.PostFormValue(FieldChallenge) == "" {
		return nil, errForm
	}
	out := make([][]byte, 0, len(fields))
	for _, field := range fields {
		value, err := base64.RawURLEncoding.DecodeString(r.PostFormValue(field))
		if err != nil || len(value) == 0 {
			return nil, errForm
		}
		out = append(out, value)
	}
	return out, nil
}

// Form is one passkey form of a page: where it posts, the purpose and binding its challenge asks for, the digest the
// page showed and the label of its button.
type Form struct {
	Action  string
	Purpose seams.Purpose
	Binding string
	Digest  string
	Label   string
}

// formTemplate is a passkey form.
func formTemplate() *template.Template {
	return template.Must(template.New("form").Parse(`<form method="post" action="{{.Action}}" ` +
		`data-passkey="assert" data-purpose="{{.Purpose}}" data-binding="{{.Binding}}" ` +
		`data-challenge="` + challengePath + `">` +
		`<input type="hidden" name="digest" value="{{.Digest}}" />` +
		`<input type="hidden" name="challenge_id" value="" />` +
		`<input type="hidden" name="credential_id" value="" />` +
		`<input type="hidden" name="client_data_json" value="" />` +
		`<input type="hidden" name="authenticator_data" value="" />` +
		`<input type="hidden" name="signature" value="" />` +
		`<p class="answers"><button type="submit"{{if .Shows}} class="shows"{{end}}>{{.Label}}</button></p>` +
		`<p class="told" role="status" aria-live="polite" data-passkey-status></p>` +
		`</form>`))
}

// challengePath is where a passkey form asks for its challenge.
const challengePath = "/_baori/v1/passkeys/challenge"

// Shows reports whether the button only shows something: it then stays outlined beside the one that changes something.
func (f Form) Shows() bool {
	return f.Purpose == seams.PurposeShow
}

// HTML renders the form. A form that does not render is a bug: it renders as nothing and is logged.
func (f Form) HTML() template.HTML {
	return Render(formTemplate(), f)
}

// Refused writes the refusal page of an error on a page route: a refusal code with the status the route lists it
// under and its one sentence, and any error with no code as a 500 that names no detail.
func Refused(w http.ResponseWriter, route chain.Route, err error) {
	refused := refusalOf(route, err)
	pages.Refused(w, refused.Status, refused.Code, refused.Sentence)
}

// refusalOf is the refusal a page route shows for an error. An error with no code is logged here, as the page names no
// detail of it.
func refusalOf(route chain.Route, err error) chain.Refused {
	code := codeOf(err)
	if code == codeFailed {
		slog.Error("a server page could not finish", "route", route.Pattern, "error", err)
		return chain.Refused{
			Status: http.StatusInternalServerError, Code: codeFailed,
			Sentence: "This page could not finish. Check the connector log, then try again.",
		}
	}
	return chain.Refused{Status: route.Refuse(code).Status, Code: code, Sentence: chain.Sentence(code)}
}

// codeFailed is the code of an error that carries none.
const codeFailed = "failed"

// codeOf is the refusal code of an error, or "failed" for an error with none.
func codeOf(err error) string {
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	return codeFailed
}

// Render executes a page body template into safe HTML for pages.Page.Body. A template that fails is a bug: it is
// logged and renders nothing.
func Render(t *template.Template, data any) template.HTML {
	var out bytes.Buffer
	if err := t.Execute(&out, data); err != nil {
		slog.Error("a server page body did not render", "template", t.Name(), "error", err)
		return ""
	}
	return template.HTML(out.String()) //nolint:gosec // rendered by html/template, every value escaped
}
