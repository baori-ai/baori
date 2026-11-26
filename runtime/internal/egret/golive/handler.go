package golive

import (
	"context"
	"errors"
	"html/template"
	"net/http"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/passkey"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// MaxLines is the most changed lines "See changes" shows; the page says how many more exist.
const MaxLines = 2000

// stagingEnvironment is the environment whose AI mark the page shows when Options name none: the AI releases on
// staging before a person promotes one.
const stagingEnvironment = "staging"

// Options are what the Go live page needs: the waiting releases and confirmations, the server passkey, the AI mark
// and diff (nil shows neither), the environment whose mark it shows (empty is staging), when a release's approval was
// co-signed (nil shows no time), what runs a release once it is confirmed (nil runs nothing here; the next try of
// the release does), the clock and the per-caller limiter.
type Options struct {
	Confirmations   seams.GoLiveConfirmations
	Passkeys        seams.PasskeyVerifier
	Diffs           seams.DiffSource
	MarkEnvironment string
	CoSigned        func(ctx context.Context, releaseDigest string) (time.Time, bool)
	OnConfirmed     func(ctx context.Context, c seams.Confirmation)
	Now             seams.Now
	Limiter         *chain.Limiter
}

// NewHandler serves the Go live page, its "See changes" view and its confirmation, each behind the per-caller
// limiter and the page body limit.
func NewHandler(opts Options) http.Handler {
	if opts.MarkEnvironment == "" {
		opts.MarkEnvironment = stagingEnvironment
	}
	h := handler{opts: opts}
	route := chain.GoLiveRoute()
	page := chain.Route{Pattern: chain.GoLivePagePattern, Param: route.Param, Codes: route.Codes}
	changes := chain.Route{
		Pattern: chain.GoLiveChangesPattern, Param: route.Param, MaxBody: route.MaxBody,
		Codes: route.Codes,
	}
	mux := http.NewServeMux()
	mux.Handle(page.Pattern, chain.Limit(page, opts.Limiter, http.HandlerFunc(h.page)))
	mux.Handle(changes.Pattern, chain.Limit(changes, opts.Limiter, chain.BodyLimit(changes,
		http.HandlerFunc(h.changes))))
	mux.Handle(route.Pattern, chain.Limit(route, opts.Limiter, chain.BodyLimit(route, http.HandlerFunc(h.confirm))))
	return mux
}

type handler struct {
	opts Options
}

// view is what the page templates read.
type view struct {
	Environment string
	Digest      string
	CoSigned    string
	Mark        string
	Changes     template.HTML
	Confirm     template.HTML
	Diff        *diffView
}

// pageTemplate is the body of the Go live page, with the diff template of "See changes".
func pageTemplate() *template.Template {
	page := template.Must(template.New("golive").Parse(
		`<p class="restates">A production release is waiting on this server. Check it, then confirm it with your ` +
			`passkey. It goes live only after you confirm.</p>` +
			`<dl><dt>Environment</dt><dd>{{.Environment}}</dd>` +
			`<dt>Release</dt><dd><code>{{.Digest}}</code></dd>` +
			`{{with .CoSigned}}<dt>Co-signed with Touch ID</dt><dd>{{.}}</dd>{{end}}</dl>` +
			`{{with .Mark}}<p class="restates" data-ai-mark>{{.}}</p>{{end}}` +
			`<p class="restates">This page shows the release and its changes. It does not say a full review ran.</p>` +
			`{{with .Diff}}{{template "diff" .}}{{else}}{{.Changes}}{{end}}` +
			`{{.Confirm}}`))
	template.Must(page.New("diff").Parse(diffTemplate))
	return page
}

// page shows the release the server holds for the digest in the path, in plain words and bound to that digest.
func (h handler) page(w http.ResponseWriter, r *http.Request) {
	h.show(w, r, nil)
}

// show renders the Go live page, with the diff when a passkey check let the person see the changes.
func (h handler) show(w http.ResponseWriter, r *http.Request, diff *diffView) {
	route := chain.GoLiveRoute()
	digest, ok := route.Digest(r)
	if !ok {
		passkey.Refused(w, route, chain.Refuse(chain.CodeDigestMismatch))
		return
	}
	if h.confirmed(w, r, digest) {
		return
	}
	environment, waiting, err := h.opts.Confirmations.Waiting(r.Context(), digest)
	if err == nil && !waiting {
		err = chain.Refuse(chain.CodeGoLiveNotWaiting)
	}
	if err != nil {
		passkey.Refused(w, route, err)
		return
	}
	v := view{Environment: environment, Digest: digest, Mark: h.mark(r.Context()), Diff: diff}
	if h.opts.CoSigned != nil {
		if at, ok := h.opts.CoSigned(r.Context(), digest); ok {
			v.CoSigned = at.UTC().Format("2 January 2006 at 15:04 UTC")
		}
	}
	action := "/_baori/v1/go-live/" + digest
	if h.opts.Diffs != nil {
		v.Changes = passkey.Form{
			Action: action + "/changes", Purpose: seams.PurposeShow, Binding: digest,
			Digest: digest, Label: "See changes",
		}.HTML()
	}
	v.Confirm = passkey.Form{
		Action: action, Purpose: seams.PurposeGoLive, Binding: digest, Digest: digest,
		Label: "Go live",
	}.HTML()
	pages.Render(w, http.StatusOK, pages.Page{
		Title: "Go live", Body: passkey.Render(pageTemplate(), v), Script: passkey.Script(),
	})
}

// confirmed shows the confirmed page when the release is already confirmed, and reports whether it did.
func (h handler) confirmed(w http.ResponseWriter, r *http.Request, digest string) bool {
	if _, done, err := h.opts.Confirmations.Confirmed(r.Context(), digest); err != nil || !done {
		return false
	}
	pages.Render(w, http.StatusOK, pages.Page{Title: "Release confirmed", Body: template.HTML(
		`<p class="restates" role="status">You confirmed this release. It goes live on this server now.</p>`)})
	return true
}

// mark is the AI mark sentence of the page, empty when the server has no AI mark.
func (h handler) mark(ctx context.Context) string {
	if h.opts.Diffs == nil {
		return ""
	}
	mark, err := h.opts.Diffs.Mark(ctx, h.opts.MarkEnvironment)
	if err != nil {
		return ""
	}
	return MarkSentence(mark.ReleasesByAI)
}

// MarkSentence is the AI mark as a sentence: "2 releases by the AI since a person last signed".
func MarkSentence(n int) string {
	switch n {
	case 0:
		return "No release by the AI since a person last signed."
	case 1:
		return "1 release by the AI since a person last signed."
	default:
		return strconv.Itoa(n) + " releases by the AI since a person last signed."
	}
}

// checked reads the shown digest and the assertion of a posted page form and verifies it for the purpose: the digest
// the page showed must be the one in the path (digest-mismatch), the release must still wait (golive-not-waiting) and
// the passkey must answer a challenge bound to that digest.
func (h handler) checked(r *http.Request, purpose seams.Purpose) (string, string, string, error) {
	digest, ok := chain.GoLiveRoute().Digest(r)
	if !ok {
		return "", "", "", chain.Refuse(chain.CodeDigestMismatch)
	}
	if err := r.ParseForm(); err != nil {
		return "", "", "", formRefusal(err)
	}
	if r.PostFormValue(passkey.FieldDigest) != digest {
		return "", "", "", chain.Refuse(chain.CodeDigestMismatch)
	}
	assertion, err := passkey.AssertionOf(r)
	if err != nil {
		return "", "", "", err
	}
	environment, waiting, err := h.opts.Confirmations.Waiting(r.Context(), digest)
	if err != nil {
		return "", "", "", err
	}
	if !waiting {
		return "", "", "", chain.Refuse(chain.CodeGoLiveNotWaiting)
	}
	person, err := h.opts.Passkeys.Verify(r.Context(), purpose, digest, assertion)
	if err != nil {
		return "", "", "", err
	}
	return digest, environment, person, nil
}

// formRefusal is body-too-large for a form over the page limit and passkey-refused for a form that does not parse.
func formRefusal(err error) error {
	if chain.IsTooLarge(err) {
		return chain.Refuse(chain.CodeBodyTooLarge)
	}
	return chain.Refuse(chain.CodePasskeyRefused)
}

// confirm records the person's Go live confirmation of the release and runs it. A release already confirmed shows
// the confirmed page again and changes nothing, so a double post is one confirmation.
func (h handler) confirm(w http.ResponseWriter, r *http.Request) {
	route := chain.GoLiveRoute()
	if digest, ok := route.Digest(r); ok && h.confirmed(w, r, digest) {
		return
	}
	digest, environment, person, err := h.checked(r, seams.PurposeGoLive)
	if err != nil {
		passkey.Refused(w, route, err)
		return
	}
	c := seams.Confirmation{ReleaseDigest: digest, Environment: environment, Person: person, At: h.opts.Now()}
	if err := h.opts.Confirmations.Confirm(r.Context(), c); err != nil {
		if errors.Is(err, seams.ErrNotFound) {
			err = chain.Refuse(chain.CodeGoLiveNotWaiting)
		}
		passkey.Refused(w, route, err)
		return
	}
	if h.opts.OnConfirmed != nil {
		h.opts.OnConfirmed(r.Context(), c)
	}
	h.confirmed(w, r, digest)
}
