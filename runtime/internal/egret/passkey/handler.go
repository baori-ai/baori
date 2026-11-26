package passkey

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"mime"
	"net/http"
	"regexp"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// HandlerOptions are what the passkey routes need: the verifier and the per-caller limiter every route sits behind.
type HandlerOptions struct {
	Verifier *Verifier
	Limiter  *chain.Limiter
}

// bindingPattern is a challenge binding: a digest, a viewing link nonce or nothing for an enrol challenge.
var bindingPattern = regexp.MustCompile(`^[A-Za-z0-9:_-]{0,128}$`)

// known reports whether a page may ask a challenge for the purpose.
func known(purpose seams.Purpose) bool {
	switch purpose {
	case seams.PurposeGoLive, seams.PurposeWidening, seams.PurposeShow, seams.PurposeView, PurposeEnrol:
		return true
	default:
		return false
	}
}

// NewHandler serves the passkey routes, each behind the per-caller limiter: GET and POST /_baori/v1/passkeys/new, the
// enrol page and the registration it posts, and POST /_baori/v1/passkeys/challenge, a fresh challenge for a page.
func NewHandler(opts HandlerOptions) http.Handler {
	h := handler{opts: opts}
	page := chain.Route{Pattern: chain.PasskeyEnrolPage, Codes: map[int][]string{
		http.StatusTooManyRequests: {chain.CodeTooManyUploads},
	}}
	enrol, challenge := chain.PasskeyEnrolRoute(), chain.ChallengeRoute()
	mux := http.NewServeMux()
	mux.Handle(page.Pattern, chain.Limit(page, opts.Limiter, http.HandlerFunc(h.page)))
	mux.Handle(enrol.Pattern, chain.Limit(enrol, opts.Limiter, chain.BodyLimit(enrol, http.HandlerFunc(h.enrol))))
	mux.Handle(challenge.Pattern, chain.Limit(challenge, opts.Limiter,
		chain.BodyLimit(challenge, http.HandlerFunc(h.challenge))))
	return mux
}

type handler struct {
	opts HandlerOptions
}

// enrolTemplate is the body of the enrol page.
func enrolTemplate() *template.Template {
	return template.Must(template.New("enrol").Parse(
		`<p class="restates">Add this device's passkey to the server. You confirm releases and policy changes on this ` +
			`server with it.</p>` +
			`<form method="post" action="/_baori/v1/passkeys/new" data-passkey="enrol" data-rp="{{.}}" ` +
			`data-challenge="` + challengePath + `">` +
			`<p class="restates"><label for="code">Enrol code from the server command</label><br />` +
			`<input id="code" name="code" autocomplete="one-time-code" required /></p>` +
			`<input type="hidden" name="challenge_id" value="" />` +
			`<input type="hidden" name="credential_id" value="" />` +
			`<input type="hidden" name="client_data_json" value="" />` +
			`<input type="hidden" name="attestation_object" value="" />` +
			`<p class="answers"><button type="submit">Add passkey</button></p>` +
			`<p class="restates" role="status" aria-live="polite" data-passkey-status></p>` +
			`</form>`))
}

// page is the enrol page: the code field and the button that asks the browser for a new passkey.
func (h handler) page(w http.ResponseWriter, _ *http.Request) {
	pages.Render(w, http.StatusOK, pages.Page{
		Title: "Add a passkey", Body: Render(enrolTemplate(), h.opts.Verifier.RPID()), Script: Script(),
	})
}

// enrol registers the passkey a filled enrol form posts and shows the result.
func (h handler) enrol(w http.ResponseWriter, r *http.Request) {
	route := chain.PasskeyEnrolRoute()
	values, err := decoded(r, []string{FieldCredential, FieldClientData, FieldAttestation})
	if err != nil {
		Refused(w, route, bodyRefusal(err, chain.CodePasskeyRefused))
		return
	}
	_, err = h.opts.Verifier.Enrol(r.Context(), r.PostFormValue(FieldCode), Registration{
		ChallengeID: r.PostFormValue(FieldChallenge), CredentialID: values[0], ClientDataJSON: values[1],
		AttestationObject: values[2],
	})
	if errors.Is(err, ErrRegistered) {
		pages.Refused(w, http.StatusConflict, "passkey-registered",
			"You already have a passkey on this server. Use it to confirm, or ask the server owner to remove it.")
		return
	}
	if err != nil {
		Refused(w, route, err)
		return
	}
	pages.Render(w, http.StatusCreated, pages.Page{Title: "Passkey added", Body: template.HTML(
		`<p class="restates">Your passkey is on this server. You can close this page.</p>`)})
}

// bodyRefusal is body-too-large for a form over the route's limit and the code asked for otherwise.
func bodyRefusal(err error, code string) error {
	if chain.IsTooLarge(err) {
		return chain.Refuse(chain.CodeBodyTooLarge)
	}
	return chain.Refuse(code)
}

// challengeAnswer is what a page reads to ask the browser for a passkey.
type challengeAnswer struct {
	ID        string    `json:"id"`
	Challenge string    `json:"challenge"`
	RPID      string    `json:"rp_id"`
	ExpiresAt time.Time `json:"expires_at"`
}

// challenge makes a challenge for the purpose and binding a page asks for, as JSON.
func (h handler) challenge(w http.ResponseWriter, r *http.Request) {
	route := chain.ChallengeRoute()
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		chain.WriteRefusal(w, route.Refuse(chain.CodeWrongMediaType))
		return
	}
	var ask struct {
		Purpose seams.Purpose `json:"purpose"`
		Binding string        `json:"binding"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&ask); err != nil || !known(ask.Purpose) || !bindingPattern.MatchString(ask.Binding) {
		code := chain.CodeWrongMediaType
		if chain.IsTooLarge(err) {
			code = chain.CodeBodyTooLarge
		}
		chain.WriteRefusal(w, route.Refuse(code))
		return
	}
	c, err := h.opts.Verifier.Challenge(r.Context(), ask.Purpose, ask.Binding)
	if err != nil {
		chain.WriteRefusal(w, route.Refuse(chain.CodeStateNotWritable))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(challengeAnswer{
		ID: c.ID, Challenge: base64.RawURLEncoding.EncodeToString(c.Bytes), RPID: c.RPID, ExpiresAt: c.ExpiresAt,
	})
}
