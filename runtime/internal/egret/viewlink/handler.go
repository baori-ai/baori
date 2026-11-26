package viewlink

import (
	"context"
	"encoding/json"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// MaxDiffLines is the most changed lines a changes view shows; the rest stay on the laptop.
const MaxDiffLines = 2000

// ScriptName is the page script under pages/static that takes the link from Egret, asks for the passkey and shows the
// answer. pages/static holds its one copy, with its CSP hash.
const ScriptName = "view.js"

// ViewScript is the source of the view page script: the one copy in pages/static.
func ViewScript() []byte {
	raw, _ := pages.Script(ScriptName)
	return raw
}

// challengePath is where the view page asks for a passkey challenge bound to the link nonce.
const challengePath = "/_baori/v1/passkeys/challenge"

// viewPath is where the view page sends the link and the passkey answer.
const viewPath = "/_baori/v1/view"

// Options are what the viewing link needs. Every field but Log and Counts is required; a handler missing one, or with
// an EgretOrigin that is not an https origin, answers every request with view-not-set-up.
type Options struct {
	// Now is the clock every time rule reads.
	Now seams.Now
	// Keys are Egret's statement keys in force; a link is verified under them alone.
	Keys StatementKeys
	// Policies is the trust policy history; the current policy decides who may view.
	Policies chain.PolicyStore
	// People gives the people document an environment's reach names (purpose names).
	People seams.PeopleStore
	// Diffs gives the AI mark and the AI diff of an environment (purpose changes).
	Diffs seams.DiffSource
	// Passkeys verifies the server-passkey assertion bound to the link nonce.
	Passkeys seams.PasskeyVerifier
	// Spent remembers used links until they expire, across restarts.
	Spent *SpentLinks
	// Limiter is the per-caller limiter both routes sit behind.
	Limiter *chain.Limiter
	// EgretOrigin is the pinned Egret console origin (BAORI_EGRET_ORIGIN): the only origin the page takes a link from
	// and the only origin it answers.
	EgretOrigin string
	// Server is this server's name as a link's audience.server names it.
	Server string
	// Log takes one line per view, answered or refused, with ids and codes alone. Nil is slog.Default().
	Log *slog.Logger
	// Counts counts answered and refused views. Nil counts into a private counter.
	Counts *Counts
}

// Counts counts views: answered, and refused by code.
type Counts struct {
	mu       sync.Mutex
	answered int
	refused  map[string]int
}

// Answered is how many views were answered.
func (c *Counts) Answered() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.answered
}

// Refused is how many views were refused, by code.
func (c *Counts) Refused() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]int, len(c.refused))
	for code, n := range c.refused {
		out[code] = n
	}
	return out
}

func (c *Counts) add(code string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if code == "" {
		c.answered++
		return
	}
	if c.refused == nil {
		c.refused = map[string]int{}
	}
	c.refused[code]++
}

// Script is the script the view page names: ScriptName once the page shell carries it, and none before, so the page
// still renders and says it waits for Egret.
func Script() string {
	if _, ok := pages.ScriptHash(ScriptName); ok {
		return ScriptName
	}
	return ""
}

// pageRoute is GET /_baori/v1/view: the page Egret opens, refused when the address carries a query.
func pageRoute() chain.Route {
	return chain.Route{Pattern: chain.ViewPagePattern, Codes: map[int][]string{
		http.StatusBadRequest:      {chain.CodeViewLinkInQuery},
		http.StatusTooManyRequests: {chain.CodeTooManyUploads},
	}}
}

// NewHandler serves the viewing link on GET and POST /_baori/v1/view, each behind the per-caller limiter. The
// connector mounts it on chain.ViewPagePattern and chain.ViewPattern.
func NewHandler(opts Options) http.Handler {
	if opts.Log == nil {
		opts.Log = slog.Default()
	}
	if opts.Counts == nil {
		opts.Counts = &Counts{}
	}
	h := &handler{opts: opts}
	if !opts.ready() {
		opts.Log.Error("the viewing link is not set up: a seam is missing or the Egret origin is not an https origin")
		return http.HandlerFunc(h.notSetUp)
	}
	page, view := pageRoute(), chain.ViewRoute()
	mux := http.NewServeMux()
	mux.Handle(page.Pattern, chain.Limit(page, opts.Limiter, http.HandlerFunc(h.page)))
	mux.Handle(view.Pattern, chain.Limit(view, opts.Limiter, chain.BodyLimit(view, http.HandlerFunc(h.view))))
	return mux
}

// ready says whether every required seam is set and the Egret origin is an https origin and nothing more.
func (o Options) ready() bool {
	return o.seamsSet() && serverPattern.MatchString(o.Server) && httpsOrigin(o.EgretOrigin)
}

// seamsSet says whether every required seam is set.
func (o Options) seamsSet() bool {
	return o.Now != nil && o.Keys != nil && o.Policies != nil && o.People != nil && o.Diffs != nil &&
		o.Passkeys != nil && o.Spent != nil && o.Limiter != nil
}

// httpsOrigin says whether a value is an https origin: a scheme and a host, nothing more.
func httpsOrigin(value string) bool {
	origin, err := url.Parse(value)
	return err == nil && origin.Scheme == "https" && origin.Host != "" && origin.User == nil &&
		origin.Path == "" && origin.RawQuery == "" && origin.Fragment == "" && origin.Opaque == ""
}

type handler struct {
	opts Options
}

// notSetUp answers every request of a handler missing a seam.
func (h *handler) notSetUp(w http.ResponseWriter, _ *http.Request) {
	h.logRefused("", CodeNotSetUp)
	pages.Refused(w, http.StatusServiceUnavailable, CodeNotSetUp, sentenceOf(CodeNotSetUp))
}

// pageData is what the view page body reads.
type pageData struct {
	Origin    string
	Challenge string
	View      string
	Header    string
	Waiting   string
	Sentences map[string]string
}

// pageTemplate is the view page body.
func pageTemplate() *template.Template {
	return template.Must(template.New("view").Parse(
		`<section data-view data-egret-origin="{{.Origin}}" data-challenge="{{.Challenge}}" data-view-path="{{.View}}" ` +
			`data-header="{{.Header}}">` +
			`<p class="restates" role="status" aria-live="polite" data-view-status>{{.Waiting}}</p>` +
			`<p class="answers" data-view-ask hidden><button type="button">Show</button></p>` +
			`<div data-view-answer hidden></div>` +
			`<ul data-view-sentences hidden>{{range $code, $sentence := .Sentences}}` +
			`<li data-code="{{$code}}">{{$sentence}}</li>{{end}}</ul>` +
			`</section>`))
}

// page is the view page: it waits for the link from Egret, and says to open it from Egret when it is alone. An
// address with a query is refused: the link never travels there.
func (h *handler) page(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		h.logRefused("", chain.CodeViewLinkInQuery)
		pages.Refused(w, http.StatusBadRequest, chain.CodeViewLinkInQuery, sentenceOf(chain.CodeViewLinkInQuery))
		return
	}
	pages.Render(w, http.StatusOK, pages.Page{
		Title: "See names or changes",
		Body: render(pageTemplate(), pageData{
			Origin: h.opts.EgretOrigin, Challenge: challengePath, View: viewPath, Header: chain.ViewLinkHeader,
			Waiting: "Waiting for the link from Egret.", Sentences: Sentences(),
		}),
		Script: Script(),
	})
}

// assertionBody is the passkey answer the page posts as JSON, each value base64url.
type assertionBody struct {
	ChallengeID       string `json:"challenge_id"`
	CredentialID      string `json:"credential_id"`
	ClientDataJSON    string `json:"client_data_json"`
	AuthenticatorData string `json:"authenticator_data"`
	Signature         string `json:"signature"`
}

// Answer is what an answered view sends the page: the reach names, or the AI mark and diff.
type Answer struct {
	Purpose      string       `json:"purpose"`
	Environment  string       `json:"environment"`
	Names        []string     `json:"names,omitempty"`
	ReleasesByAI int          `json:"releases_by_ai,omitempty"`
	Files        []answerFile `json:"files,omitempty"`
	Lines        []answerLine `json:"lines,omitempty"`
	TotalLines   int          `json:"total_lines,omitempty"`
	Cut          bool         `json:"cut,omitempty"`
}

// answerFile is one changed file as the page reads it.
type answerFile struct {
	Path    string `json:"path"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

// answerLine is one changed line as the page reads it.
type answerLine struct {
	Op   string `json:"op"`
	File string `json:"file"`
	Text string `json:"text"`
}

// view answers one link: a query is refused first, then the link is read and verified, its time checked, the passkey
// answer read, the link spent, the person checked against the current policy and the passkey verified bound to the
// nonce. Only then are the names or the diff read.
func (h *handler) view(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		h.refuse(w, "", chain.Refuse(chain.CodeViewLinkInQuery))
		return
	}
	ctx := r.Context()
	link, err := readLink(ctx, h.opts.Keys, h.opts.Server, r.Header.Get(chain.ViewLinkHeader))
	if err == nil {
		err = link.timely(h.opts.Now())
	}
	if err != nil {
		h.refuse(w, "", err)
		return
	}
	assertion, err := readAssertion(r)
	if err != nil {
		h.refuse(w, link.Person, err)
		return
	}
	policy, err := h.checkLink(ctx, link, assertion)
	if err != nil {
		h.refuse(w, link.Person, err)
		return
	}
	answer, err := h.answer(ctx, link, policy)
	if err != nil {
		h.refuse(w, link.Person, err)
		return
	}
	h.opts.Counts.add("")
	h.opts.Log.Info("viewing link answered", "person", link.Person, "environment", link.Environment,
		"purpose", link.Purpose, "at", h.opts.Now().UTC())
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(answer)
}

// checkLink spends the link and checks the person: in the current policy, with the link for this project and an
// environment of it, and the one whose passkey answered the challenge bound to the nonce.
func (h *handler) checkLink(ctx context.Context, link Link, assertion seams.Assertion) (contract.TrustPolicy, error) {
	fresh, err := h.opts.Spent.Spend(link.Nonce, link.keptUntil())
	if err != nil {
		return contract.TrustPolicy{}, err
	}
	if !fresh {
		return contract.TrustPolicy{}, chain.Refuse(chain.CodeViewLinkUsed)
	}
	policy, err := h.currentPolicy()
	if err != nil {
		return contract.TrustPolicy{}, err
	}
	if !inPolicy(policy, link.Person) {
		return contract.TrustPolicy{}, chain.Refuse(chain.CodeViewPersonNotInPolicy)
	}
	if _, ok := policy.Environments[link.Environment]; !ok || string(policy.Project) != string(link.Audience.Project) {
		return contract.TrustPolicy{}, chain.Refuse(chain.CodeViewLinkBad)
	}
	person, err := h.opts.Passkeys.Verify(ctx, seams.PurposeView, link.Nonce, assertion)
	if err != nil {
		return contract.TrustPolicy{}, err
	}
	if person != link.Person {
		return contract.TrustPolicy{}, chain.Refuse(chain.CodePasskeyRefused)
	}
	return policy, nil
}

// currentPolicy is the trust policy in force. With none, nobody is in the policy.
func (h *handler) currentPolicy() (contract.TrustPolicy, error) {
	current, ok, err := h.opts.Policies.Current()
	if err != nil {
		return contract.TrustPolicy{}, err
	}
	if !ok {
		return contract.TrustPolicy{}, chain.Refuse(chain.CodeViewPersonNotInPolicy)
	}
	var policy contract.TrustPolicy
	if err := json.Unmarshal(current.Payload, &policy); err != nil {
		return contract.TrustPolicy{}, err
	}
	return policy, nil
}

// inPolicy says whether a person holds a key of the policy.
func inPolicy(policy contract.TrustPolicy, person string) bool {
	for _, key := range policy.Keys {
		if key.Person == person {
			return true
		}
	}
	return false
}
