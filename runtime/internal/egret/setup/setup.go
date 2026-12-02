// Package setup is the connector's set-up page, GET and POST /_baori/v1/setup on its TLS public address: on an install
// that carries BAORI_ENROL_PROOF_KEY_SHA256 in place of the enrolment proof key, the server owner pastes the key once,
// the page holds it only when its sha256 is that digest, and the connector enrols with it with no restart. The page
// never echoes what was pasted, never shows the digest, limits tries per caller and for the whole page, and closes
// for good once the connector is enrolled.
package setup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// The settings the set-up page reads, and its path.
const (
	DigestSetting     = "BAORI_ENROL_PROOF_KEY_SHA256"
	KeySetting        = "BAORI_ENROL_PROOF_KEY"
	PublicAddrSetting = "BAORI_CONNECTOR_PUBLIC_ADDR"
	OriginSetting     = "BAORI_CONNECTOR_ORIGIN"
	Path              = "/_baori/v1/setup"
	// MaxBody is the set-up page's body limit: a page post.
	MaxBody int64 = 16 << 10
)

// The refusal codes of the set-up page.
const (
	CodeMismatch    = "setup-secret-mismatch"
	CodeMalformed   = "setup-key-malformed"
	CodeRateLimited = "setup-rate-limited"
	CodeClosed      = "setup-closed"
	CodeEnrolling   = "setup-enrolling"
	CodeAccepted    = "setup-accepted"
	CodeNotHeld     = "setup-not-held"
)

// The fixed copy of the set-up page.
const (
	MismatchSentence = "This is not the key for this server. Paste the enrolment key Egret showed you when you " +
		"started the set-up."
	MalformedSentence   = "The key is 64 letters and digits. Paste the whole key again."
	RateLimitedSentence = "Too many tries. Wait a minute, then try again."
	ClosedSentence      = "This server already has its key or is enrolled. Nothing more to do here."
	AcceptedSentence    = "The key is held and the connector is enrolling now. You can close this window. " +
		"See the result of enrolment on the Egret dashboard or in the connector log."
	EnrollingSentence = "This server holds its key and is enrolling now. See the result of enrolment on the Egret " +
		"dashboard or in the connector log."
	ExpiredSentence = "Get a new enrol code from Egret, put it in this server's enrol code setting and restart the " +
		"server. Your key is kept."
	NotHeldSentence = "The key could not be kept on this server. Check the connector log, then paste the key again."
	FormSentence    = "Paste the enrolment key you were given when you set up this server. It is used once to " +
		"enrol this server with Egret."
	Title = "Set up this server"
)

// The attempt limits: at most PerCaller wrong tries by one caller and PerPage wrong tries on the whole page in any
// minute. A paste of the right key is never limited.
const (
	PerCaller   = 5
	PerPage     = 30
	limitWindow = time.Minute
	// maxCallers bounds how many callers the limiter remembers before it drops those with no try in the window.
	maxCallers = 4096
	ipv6Block  = 64
	// WaitEvery is how often the connector logs that it still waits for the key.
	WaitEvery = time.Hour
)

// The roles a state's sentence is shown with: a status, or an alert for what the owner must fix.
const (
	roleStatus = "status"
	roleAlert  = "alert"
)

// state is where the page is: open for a paste, holding a key while the connector enrols, holding a key whose enrol
// code expired, or closed.
type state int

const (
	stateOpen state = iota
	stateHeld
	stateExpired
	stateClosed
)

// Options are what the set-up page reads at start: the environment, the connector folder the key is held in, the
// connector state store that says whether it is enrolled, the clock and the log.
type Options struct {
	Env   func(string) string
	Dir   string
	Store egret.Store
	Clock seams.Clock
	Log   io.Writer
}

// Page is the set-up page and its held key store. A nil Page is an install with no digest: no route, no wait.
type Page struct {
	held   *Held
	link   string
	clock  seams.Clock
	log    io.Writer
	limits *limiter
	mu     sync.Mutex
	state  state
	// refused counts the refused tries since the last count was logged at loggedAt.
	refused  int
	loggedAt time.Time
}

// FromEnv reads BAORI_ENROL_PROOF_KEY_SHA256 at start. Unset, it gives no page and the connector enrols as before. Set,
// it must be 64 lowercase hex characters and BAORI_CONNECTOR_PUBLIC_ADDR must be set; when BAORI_ENROL_PROOF_KEY is set
// too, its sha256 must be the digest, and the settings key is used with the page closed. A connector already enrolled
// gets a closed page and its held key file removed; a key an earlier start held is used again with no form.
func FromEnv(o Options) (*Page, error) {
	raw := o.Env(DigestSetting)
	if raw == "" {
		return nil, nil
	}
	encoded := strings.TrimSpace(raw)
	if !wellFormed(encoded) {
		return nil, fmt.Errorf("set %s to the sha256 of the enrolment proof key as 64 lowercase hex characters",
			DigestSetting)
	}
	var digest [sha256.Size]byte
	_, _ = hex.Decode(digest[:], []byte(encoded))
	if o.Env(PublicAddrSetting) == "" {
		return nil, fmt.Errorf("set %s: the set-up page that takes the key %s names is served only on the public "+
			"address", PublicAddrSetting, DigestSetting)
	}
	held, err := openHeld(o.Dir, digest)
	if err != nil {
		return nil, err
	}
	page := &Page{held: held, link: linkOf(o.Env(OriginSetting)), clock: o.Clock, log: o.Log, limits: &limiter{}}
	return page, page.start(egret.Secret(o.Env, KeySetting), o.Store)
}

// start sets where the page starts: closed with the settings key or once enrolled, holding a key an earlier start
// held, or open.
func (p *Page) start(settingsKey string, store egret.Store) error {
	if settingsKey != "" && !p.held.matches([]byte(settingsKey)) {
		return fmt.Errorf("%s and %s name different keys: set only one of them, or set the digest of the same key",
			KeySetting, DigestSetting)
	}
	if store != nil {
		current, err := store.Load()
		if err != nil {
			return err
		}
		if current.Enrolled {
			p.state = stateClosed
			return p.held.remove()
		}
	}
	switch {
	case settingsKey != "":
		p.state = stateClosed
	case p.held.heldKey() != nil:
		p.state = stateHeld
	}
	return nil
}

// linkOf is where the waiting line sends the owner: the page on this server's https origin when
// BAORI_CONNECTOR_ORIGIN names one, else the page's path on the server's public address, since the public listen
// address is a bind address such as 0.0.0.0:8444 and no link.
func linkOf(origin string) string {
	parsed, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return Path + " at this server's public address"
	}
	return "https://" + parsed.Host + Path
}

// wellFormed reports whether a value is exactly 64 lowercase hex characters.
func wellFormed(value string) bool {
	if len(value) != keyLength {
		return false
	}
	for _, c := range value {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ProofKey is the connector's wait for the key: nil when the page is closed, since the settings key is used or the
// connector is enrolled, and otherwise the held store's wait with the waiting line logged at start and every hour.
func (p *Page) ProofKey() func(context.Context) ([]byte, error) {
	if p == nil || p.current() == stateClosed {
		return nil
	}
	return p.wait
}

func (p *Page) wait(ctx context.Context) ([]byte, error) {
	if key := p.held.heldKey(); key != nil {
		return key, nil
	}
	waiting, stop := context.WithCancel(ctx)
	var logged sync.WaitGroup
	logged.Go(func() {
		for {
			_, _ = fmt.Fprintf(p.log, "connector: waiting for the enrolment key on %s; open it and paste the key once\n",
				p.link)
			if p.clock.Sleep(waiting, WaitEvery) != nil || waiting.Err() != nil {
				return
			}
		}
	})
	defer logged.Wait()
	defer stop()
	return p.held.Wait(ctx)
}

// Enrol wraps the enrol request when the key comes from the page: an expired enrol code keeps the key and the page
// shows the fix until the connector is stopped, so the owner sets a new code and restarts it. Any other refusal stops
// the connector with the key kept. An enrolment Egret accepts keeps the key too, until Enrolled runs once the enrolled
// state is saved.
func (p *Page) Enrol(next func(context.Context, *http.Client, egret.EnrolRequest) error,
) func(context.Context, *http.Client, egret.EnrolRequest) error {
	if p == nil || next == nil || p.current() == stateClosed {
		return next
	}
	return func(ctx context.Context, client *http.Client, request egret.EnrolRequest) error {
		err := next(ctx, client, request)
		if errors.Is(err, egret.ErrCodeExpired) {
			p.set(stateExpired)
			_, _ = fmt.Fprintln(p.log, "connector: the enrol code has expired.", ExpiredSentence)
			<-ctx.Done()
		}
		return err
	}
}

// Enrolled is what the connector runs once its enrolled state is saved: it closes the page and removes the held key
// file, so a save that fails keeps the key for the next start. Nil when the page is closed from the start.
func (p *Page) Enrolled() func() {
	if p == nil || p.current() == stateClosed {
		return nil
	}
	return func() {
		p.set(stateClosed)
		if removed := p.held.remove(); removed != nil {
			_, _ = fmt.Fprintln(p.log, "connector:", removed)
		}
	}
}

func (p *Page) current() state {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state
}

func (p *Page) set(to state) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.state = to
}

// ServeHTTP answers GET with the page for where it is and POST with one try at the key. The right key is checked
// first and always taken while the page is open, so callers who share an address cannot lock the owner out; only a
// wrong or malformed paste counts against the limits.
func (p *Page) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		p.show(w, http.StatusOK, p.current(), nil)
		return
	}
	caller, now := callerOf(r), p.clock.Now()
	if at := p.current(); at != stateOpen {
		p.refusedTry(caller, now)
		p.show(w, http.StatusConflict, at, nil)
		return
	}
	status, refusal := p.try(r, caller, now)
	if status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "60")
	}
	at := p.current()
	if status == http.StatusConflict && at == stateOpen {
		at = stateHeld
	}
	p.show(w, status, at, refusal)
}

// try reads one pasted key, trimmed. A key whose sha256 is the digest is held once, with no limit; a key held by
// another try at the same moment, or earlier, closes the page for this try. Any other paste is counted: past a limit
// it is setup-rate-limited, else a key that is not 64 lowercase hex characters is malformed and any other a mismatch.
func (p *Page) try(r *http.Request, caller string, now time.Time) (int, *pages.Refusal) {
	key, ok := pastedKey(r)
	if ok && p.held.matches(key) {
		_, _ = fmt.Fprintf(p.log, "connector: set-up attempt from %s at %s\n", caller, now.UTC().Format(time.RFC3339))
		return p.hold(key)
	}
	p.refusedTry(caller, now)
	switch {
	case !p.limits.take(caller, now):
		return http.StatusTooManyRequests, &pages.Refusal{Code: CodeRateLimited, Sentence: RateLimitedSentence}
	case !ok:
		return http.StatusBadRequest, &pages.Refusal{Code: CodeMalformed, Sentence: MalformedSentence}
	default:
		return http.StatusForbidden, &pages.Refusal{Code: CodeMismatch, Sentence: MismatchSentence}
	}
}

// pastedKey is the posted key, trimmed, and whether it is 64 lowercase hex characters.
func pastedKey(r *http.Request) ([]byte, bool) {
	if r.ParseForm() != nil {
		return nil, false
	}
	key := strings.TrimSpace(r.PostForm.Get("key"))
	return []byte(key), wellFormed(key)
}

// hold holds the matching key once and gives the answer to the try.
func (p *Page) hold(key []byte) (int, *pages.Refusal) {
	err := p.held.hold(key, func() { p.set(stateHeld) })
	if errors.Is(err, errHeld) {
		return http.StatusConflict, nil
	}
	if err != nil {
		_, _ = fmt.Fprintln(p.log, "connector:", err)
		return http.StatusInternalServerError, &pages.Refusal{Code: CodeNotHeld, Sentence: NotHeldSentence}
	}
	return http.StatusOK, &pages.Refusal{}
}

// refusedTry counts one refused try and logs the count at most once a minute, by caller and time only, so a flood of
// posts writes one line a minute.
func (p *Page) refusedTry(caller string, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.refused++
	if !p.loggedAt.IsZero() && now.Sub(p.loggedAt) < limitWindow {
		return
	}
	_, _ = fmt.Fprintf(p.log, "connector: %d refused set-up attempts since the last count, the last from %s at %s\n",
		p.refused, caller, now.UTC().Format(time.RFC3339))
	p.refused, p.loggedAt = 0, now
}

// bodyTemplate is the page body for each state: the form while open (and after a refused try), the accepted or held
// state, the expired enrol code fix, or closed. Its input is never rendered with a value.
func bodyTemplate() *template.Template {
	return template.Must(template.New("setup").Parse(`{{if .Form}}<p class="restates">` + FormSentence + `</p>
<form class="setup" method="post" action="` + Path + `">
<label class="field-label" for="setup-key">Enrolment key</label>
<input class="field" id="setup-key" name="key" type="password" autocomplete="off" spellcheck="false" ` +
		`autocapitalize="off" autofocus required>
<button class="submit" type="submit">Set up this server</button>
</form>{{else}}<p class="restates" role="{{.Role}}" data-code="{{.Code}}">{{.Sentence}}</p>{{end}}`))
}

// view is what the body template reads.
type view struct {
	Form                 bool
	Role, Code, Sentence string
}

// show renders the page for a state. A refusal with a code is shown above the form; an empty refusal is the
// accepted answer to the try that held the key.
func (p *Page) show(w http.ResponseWriter, status int, at state, refusal *pages.Refusal) {
	v := viewOf(at, status)
	if refusal != nil && refusal.Code == "" {
		v, refusal = view{Role: roleStatus, Code: CodeAccepted, Sentence: AcceptedSentence}, nil
	}
	var out strings.Builder
	_ = bodyTemplate().Execute(&out, v)
	pages.Render(w, status, pages.Page{
		Title: Title, Body: template.HTML(out.String()), //nolint:gosec // rendered by html/template, escaped
		Refusal: refusal, Full: true,
	})
}

// viewOf is the body for a state. A post the page cannot take, since a key is held or the page is closed, is
// answered setup-closed with the held state after it, never as a failure.
func viewOf(at state, status int) view {
	held := map[state]view{
		stateHeld:    {Role: roleStatus, Code: CodeEnrolling, Sentence: EnrollingSentence},
		stateExpired: {Role: roleAlert, Code: egret.ErrCodeExpired.Code, Sentence: ExpiredSentence},
	}
	v, holds := held[at]
	switch {
	case at == stateOpen:
		return view{Form: true}
	case status == http.StatusConflict || at == stateClosed:
		closed := view{Role: roleStatus, Code: CodeClosed, Sentence: ClosedSentence}
		if holds {
			closed.Sentence += " " + v.Sentence
		}
		return closed
	default:
		return v
	}
}

// limiter counts wrong set-up tries per caller and for the whole page over the last minute, by the page's clock alone.
type limiter struct {
	mu     sync.Mutex
	starts map[string][]time.Time
	page   []time.Time
}

// take counts one try, or refuses it when the caller or the whole page reached its limit in the last minute. A refused
// try is not counted.
func (l *limiter) take(caller string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.starts == nil || len(l.starts) >= maxCallers {
		kept := map[string][]time.Time{}
		for who, starts := range l.starts {
			if recent := within(starts, now); len(recent) > 0 {
				kept[who] = recent
			}
		}
		l.starts = kept
	}
	l.starts[caller], l.page = within(l.starts[caller], now), within(l.page, now)
	if len(l.starts[caller]) >= PerCaller || len(l.page) >= PerPage {
		return false
	}
	l.starts[caller] = append(l.starts[caller], now)
	l.page = append(l.page, now)
	return true
}

func within(starts []time.Time, now time.Time) []time.Time {
	var recent []time.Time
	for _, at := range starts {
		if now.Sub(at) < limitWindow {
			recent = append(recent, at)
		}
	}
	return recent
}

// callerOf is the caller's remote address without its port; an IPv6 caller counts by its /64, as the upload routes
// count it.
func callerOf(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil || addr.Unmap().Is4() {
		return host
	}
	return netip.PrefixFrom(addr.WithZone(""), ipv6Block).Masked().String()
}
