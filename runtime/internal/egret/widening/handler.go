package widening

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/passkey"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// Apply puts a confirmed widening policy in force: the policy route's checks against the policy in force, then the
// append (policyapi.Apply).
type Apply func(ctx context.Context, signed chain.Signed) error

// Options are what the widening page needs: the waiting widening, the server passkey, the policy in force, the
// people documents (nil shows no names), what puts a confirmed policy in force, the clock and the per-caller limiter.
type Options struct {
	Widenings seams.PendingWidenings
	Passkeys  seams.PasskeyVerifier
	Policies  chain.PolicyStore
	People    seams.PeopleStore
	Apply     Apply
	Now       seams.Now
	Limiter   *chain.Limiter
}

// NewHandler serves the widening page, its "See the change" view and its confirmation, each behind the per-caller
// limiter and the page body limit.
func NewHandler(opts Options) http.Handler {
	h := handler{opts: opts}
	route := chain.WideningRoute()
	page := chain.Route{Pattern: chain.WideningPagePattern, Param: route.Param, Codes: route.Codes}
	show := chain.Route{
		Pattern: chain.WideningShowPattern, Param: route.Param, MaxBody: route.MaxBody,
		Codes: route.Codes,
	}
	mux := http.NewServeMux()
	mux.Handle(page.Pattern, chain.Limit(page, opts.Limiter, http.HandlerFunc(h.page)))
	mux.Handle(show.Pattern, chain.Limit(show, opts.Limiter, chain.BodyLimit(show, http.HandlerFunc(h.show))))
	mux.Handle(route.Pattern, chain.Limit(route, opts.Limiter, chain.BodyLimit(route, http.HandlerFunc(h.confirm))))
	return mux
}

type handler struct {
	opts Options
}

// view is what the page template reads: the counts shown openly, the detail shown after a passkey check and the
// forms.
type view struct {
	Digest  string
	Counts  []string
	Detail  *detail
	Show    template.HTML
	Confirm template.HTML
}

// detail is the before and after of a widening, shown only after a passkey check because it names people.
type detail struct {
	Environments []string
	Domains      []string
	Limits       []string
	People       []peopleView
}

type peopleView struct {
	Environment string
	Names       []string
	Missing     bool
}

// pageTemplate is the body of the widening page.
func pageTemplate() *template.Template {
	return template.Must(template.New("widening").Parse(
		`<p class="restates">Someone sent a trust policy that lets releases reach more. The policy in force stays until ` +
			`a person confirms this change with their passkey.</p>` +
			`<ul>{{range .Counts}}<li>{{.}}</li>{{end}}</ul>` +
			`{{with .Detail}}<section aria-labelledby="detail"><h2 id="detail">The change</h2>` +
			`{{with .Environments}}<p class="restates">Environments added: {{range $i, $e := .}}{{if $i}}, {{end}}` +
			`{{$e}}{{end}}</p>{{end}}` +
			`{{with .Domains}}<p class="restates">Domains added: {{range $i, $d := .}}{{if $i}}, {{end}}{{$d}}{{end}}` +
			`</p>{{end}}` +
			`{{range .Limits}}<p class="restates">{{.}}</p>{{end}}` +
			`{{range .People}}<p class="restates">People added to {{.Environment}}: {{if .Missing}}the new people ` +
			`list is not on this server yet.{{else}}{{range $i, $n := .Names}}{{if $i}}, {{end}}{{$n}}{{end}}{{end}}` +
			`</p>{{end}}</section>{{end}}` +
			`{{.Show}}{{.Confirm}}` +
			`<p class="restates"><a class="step" href="?left=pending">Leave pending</a></p>`))
}

// page shows the waiting widening's counts openly, and "Left pending" when the person chose to leave it.
func (h handler) page(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("left") == "pending" {
		pages.Render(w, http.StatusOK, pages.Page{Title: "Left pending", Body: template.HTML(
			`<p class="restates" role="status">Nothing changed. The trust policy in force stays as it is.</p>`)})
		return
	}
	h.render(w, r, nil)
}

func (h handler) render(w http.ResponseWriter, r *http.Request, shown *detail) {
	route := chain.WideningRoute()
	waiting, err := h.waiting(r)
	if err != nil {
		passkey.Refused(w, route, err)
		return
	}
	action := "/_baori/v1/widening/" + waiting.Digest
	v := view{
		Digest: waiting.Digest, Counts: counts(waiting), Detail: shown,
		Confirm: passkey.Form{
			Action: action, Purpose: seams.PurposeWidening, Binding: waiting.Digest,
			Digest: waiting.Digest, Label: "Confirm the change",
		}.HTML(),
	}
	if shown == nil {
		v.Show = passkey.Form{
			Action: action + "/show", Purpose: seams.PurposeShow, Binding: waiting.Digest,
			Digest: waiting.Digest, Label: "See the change",
		}.HTML()
	}
	pages.Render(w, http.StatusOK, pages.Page{
		Title: "Confirm a wider trust policy", Body: passkey.Render(pageTemplate(), v), Script: passkey.Script(),
	})
}

// waiting gives the widening waiting under the digest in the path: digest-mismatch for a path that is not a digest
// and widening-not-waiting when none waits under it.
func (h handler) waiting(r *http.Request) (seams.Widening, error) {
	digest, ok := chain.WideningRoute().Digest(r)
	if !ok {
		return seams.Widening{}, chain.Refuse(chain.CodeDigestMismatch)
	}
	waiting, ok, err := h.opts.Widenings.Waiting(r.Context())
	if err != nil {
		return seams.Widening{}, err
	}
	if !ok || waiting.Digest != digest {
		return seams.Widening{}, chain.Refuse(chain.CodeWideningNotWaiting)
	}
	return waiting, nil
}

// counts are the open lines of the page: numbers only, no name.
func counts(w seams.Widening) []string {
	out := []string{
		"People added: " + strconv.Itoa(w.PeopleAdded),
		"Domains added: " + strconv.Itoa(len(w.DomainsAdded)),
		"Environments added: " + strconv.Itoa(len(w.EnvironmentsAdded)),
	}
	if w.LimitsRaised {
		return append(out, "Plan limits raised: yes")
	}
	return append(out, "Plan limits raised: no")
}

// checked reads a posted page form and verifies its passkey for the purpose, bound to the waiting widening's digest.
func (h handler) checked(r *http.Request, purpose seams.Purpose) (seams.Widening, string, error) {
	if err := r.ParseForm(); err != nil {
		if chain.IsTooLarge(err) {
			return seams.Widening{}, "", chain.Refuse(chain.CodeBodyTooLarge)
		}
		return seams.Widening{}, "", chain.Refuse(chain.CodePasskeyRefused)
	}
	waiting, err := h.waiting(r)
	if err != nil {
		return seams.Widening{}, "", err
	}
	if r.PostFormValue(passkey.FieldDigest) != waiting.Digest {
		return seams.Widening{}, "", chain.Refuse(chain.CodeDigestMismatch)
	}
	assertion, err := passkey.AssertionOf(r)
	if err != nil {
		return seams.Widening{}, "", err
	}
	person, err := h.opts.Passkeys.Verify(r.Context(), purpose, waiting.Digest, assertion)
	return waiting, person, err
}

// show shows the before and after of the waiting widening after a passkey check of purpose show.
func (h handler) show(w http.ResponseWriter, r *http.Request) {
	route := chain.WideningRoute()
	waiting, _, err := h.checked(r, seams.PurposeShow)
	if err != nil {
		passkey.Refused(w, route, err)
		return
	}
	shown, err := h.detail(r.Context(), waiting)
	if err != nil {
		passkey.Refused(w, route, err)
		return
	}
	h.render(w, r, shown)
}

// detail reads the before and after of a widening from the policy in force, the held policy and the people documents.
func (h handler) detail(ctx context.Context, waiting seams.Widening) (*detail, error) {
	current, found, err := h.opts.Policies.Current()
	if err != nil || !found {
		return nil, errors.Join(err, errors.New("the policy in force cannot be read"))
	}
	var before, after contract.TrustPolicy
	if json.Unmarshal(current.Payload, &before) != nil || json.Unmarshal(waiting.Signed.Payload, &after) != nil {
		return nil, chain.Refuse(chain.CodeStateNotWritable)
	}
	out := &detail{
		Environments: waiting.EnvironmentsAdded, Domains: waiting.DomainsAdded,
		Limits: limitLines(before.Limits, after.Limits),
	}
	names := slices.Sorted(func(yield func(string) bool) {
		for name := range after.Environments {
			if !yield(name) {
				return
			}
		}
	})
	for _, name := range names {
		was, ok := before.Environments[name]
		now := after.Environments[name]
		if !ok || was.Reach.PeopleDocument == now.Reach.PeopleDocument {
			continue
		}
		out.People = append(out.People, h.added(ctx, name, string(was.Reach.PeopleDocument),
			string(now.Reach.PeopleDocument)))
	}
	return out, nil
}

// added lists the people a new people document adds to an environment, or says the document is not here yet.
func (h handler) added(ctx context.Context, environment, before, after string) peopleView {
	view := peopleView{Environment: environment}
	if h.opts.People == nil {
		view.Missing = true
		return view
	}
	fresh, err := h.opts.People.Get(ctx, after)
	if err != nil {
		view.Missing = true
		return view
	}
	var old []string
	if held, err := h.opts.People.Get(ctx, before); err == nil {
		old = held.People
	}
	for _, person := range fresh.People {
		if !slices.ContainsFunc(old, func(was string) bool { return strings.EqualFold(was, person) }) {
			view.Names = append(view.Names, person)
		}
	}
	return view
}

// limitLines say how the plan limits change: before and after, "no limit" for none.
func limitLines(before, after *contract.TrustPolicyLimits) []string {
	if before == nil && after == nil {
		return nil
	}
	environments := func(l *contract.TrustPolicyLimits) string {
		if l == nil {
			return "no limit"
		}
		return strconv.FormatInt(l.MaxEnvironments, 10)
	}
	runs := func(l *contract.TrustPolicyLimits) string {
		if l == nil || l.MaxRunsPerDay == nil {
			return "no limit"
		}
		return strconv.FormatInt(*l.MaxRunsPerDay, 10)
	}
	return []string{
		"Most environments: " + environments(before) + " before, " + environments(after) + " after.",
		"Most runs a day: " + runs(before) + " before, " + runs(after) + " after.",
	}
}

// confirm takes the waiting widening after a passkey check of purpose widening bound to its digest and puts it in
// force. A replaced widening is widening-not-waiting.
func (h handler) confirm(w http.ResponseWriter, r *http.Request) {
	route := chain.WideningRoute()
	waiting, person, err := h.checked(r, seams.PurposeWidening)
	if err != nil {
		passkey.Refused(w, route, err)
		return
	}
	signed, err := h.opts.Widenings.Confirm(r.Context(), waiting.Digest, person)
	if errors.Is(err, seams.ErrNotFound) {
		err = chain.Refuse(chain.CodeWideningNotWaiting)
	}
	if err == nil {
		err = h.opts.Apply(r.Context(), signed)
	}
	if err != nil {
		passkey.Refused(w, route, err)
		return
	}
	slog.Info("a person confirmed a wider trust policy", "person", person, "digest", waiting.Digest,
		"at", h.opts.Now().UTC())
	pages.Render(w, http.StatusOK, pages.Page{Title: "Change confirmed", Body: template.HTML(
		`<p class="restates" role="status">The wider trust policy is in force on this server now.</p>`)})
}
