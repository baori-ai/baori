package egret_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	"github.com/baori-ai/baori/runtime/internal/callers/egret"
	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	baoriegret "github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/signin"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/consoletable"

	_ "modernc.org/sqlite"
)

const (
	public      = "https://runtime.acme.example"
	egretURL    = "https://egret.example"
	environment = "env-acme-prod"
	company     = "co-acme"
	paneOrigin  = "https://app.egret.example"
)

var noon = time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC) //nolint:gochecknoglobals // one fixed instant

type grant struct {
	state, nonce, challenge string
	used                    bool
}

// fakeEgret plays Egret's sign-in address and its exchange: a code is given only for an attempt a browser started, and
// exchanged once, only with a request signed by the connector key and the attempt's secret part.
type fakeEgret struct {
	mu         sync.Mutex
	token      *ecdsa.PrivateKey
	connector  *ecdsa.PublicKey
	seen       *baoriegret.NonceGuard
	codes      map[string]*grant
	now        func() time.Time
	mutate     func(*egret.Statement)
	confirm    func(*stepup.ConfirmationClaims)
	calls      []egret.ExchangeRequest
	snapshot   string
	replay     string
	last       string
	jws        bool
	jwsConfirm bool
	confirmed  string
	sequence   int64
}

func (f *fakeEgret) keys(kid string) (signing.JWK, error) {
	if kid != "egret-1" {
		return signing.JWK{}, errors.New("unknown key")
	}
	return signing.JWK{Public: &f.token.PublicKey}, nil
}

// authorise answers a browser at Egret's sign-in address with a code for the attempt the address names.
func (f *fakeEgret) authorise(location *url.URL) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	code := fmt.Sprintf("code-%d", len(f.codes)+1)
	q := location.Query()
	f.codes[code] = &grant{state: q.Get("state"), nonce: q.Get("nonce"), challenge: q.Get("code_challenge")}
	return code
}

func digestOf(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func (f *fakeEgret) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	var sig baoriegret.Signature
	var req egret.ExchangeRequest
	_ = json.Unmarshal([]byte(r.Header.Get(egret.HeaderSignature)), &sig)
	_ = json.Unmarshal(body, &req)
	f.calls = append(f.calls, req)
	refuse := &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader(`{}`))}
	if verifyConnector(f.connector, sig, body, f.now(), f.seen.Seen) != nil || sig.Path != r.URL.Path {
		return refuse, nil
	}
	g, found := f.codes[req.Code]
	if !found || g.used || req.Attempt != digestOf(g.state) || signin.Challenge(req.AttemptSecret) != g.challenge {
		return refuse, nil
	}
	g.used = true
	reply := egret.ExchangeReply{Statement: f.statement(g)}
	if f.replay != "" {
		reply.Statement = f.replay
	}
	f.last = reply.Statement
	if req.Challenge != "" {
		reply.Confirmation = f.confirmation(req)
	}
	data, _ := json.Marshal(reply)
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
}

func (f *fakeEgret) statement(g *grant) string {
	now := f.now()
	s := egret.Statement{
		Issuer: egretURL, Audience: environment, Subject: "user-sara", Company: company, SnapshotVersion: f.snapshot,
		AuthTime: now.Add(-time.Minute).Unix(), AMR: []string{"webauthn"}, Attempt: digestOf(g.state),
		Freshness: f.fresh(5 * time.Minute), ContractVersion: egret.ContractVersion,
	}
	if f.mutate != nil {
		f.mutate(&s)
	}
	return f.sign(dsse.PayloadTypeC9IdentityStatement, s, f.jws)
}

// fresh is the freshness of a document Egret issues now for a lifetime, with a new nonce and the next sequence.
func (f *fakeEgret) fresh(lifetime time.Duration) baoriegret.Freshness {
	f.sequence++
	return baoriegret.NewFreshness(f.now(), lifetime, f.sequence)
}

// sign signs a document as Egret does: a DSSE envelope with its payload type, or a compact JWS when the fake plays an
// Egret not yet on DSSE.
func (f *fakeEgret) sign(pt dsse.PayloadType, document any, jws bool) string {
	if jws {
		token, _ := signing.SignJWT(f.token, "egret-1", document)
		return token
	}
	signer, _ := dsse.NewSigner("egret-1", dsse.SchemeECDSAP256SHA256, f.token)
	envelope, _ := baoriegret.SignDocument(signer, pt, document)
	return string(envelope)
}

func (f *fakeEgret) confirmation(req egret.ExchangeRequest) string {
	now := f.now()
	c := stepup.ConfirmationClaims{
		Issuer: egretURL, Audience: environment, Subject: "user-sara", Challenge: req.Challenge,
		ActionDigest: req.ActionDigest, AMR: []string{"webauthn"}, AuthTime: now.Unix(),
		Freshness: f.fresh(2 * time.Minute), ContractVersion: stepup.ContractVersion,
	}
	if f.confirm != nil {
		f.confirm(&c)
	}
	f.confirmed = f.sign(dsse.PayloadTypeC9Confirmation, c, f.jwsConfirm)
	return f.confirmed
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	return nil
}

type world struct {
	t        *testing.T
	clock    *clock
	egret    *fakeEgret
	issuer   *egret.Issuer
	service  *console.Service
	sessions *consoletable.Table
	db       *sql.DB
	gate     *stepup.Gate
	events   []console.Event
	key      *ecdsa.PrivateKey
}

func (w *world) issuerKey(t *testing.T) cryptojob.PrivateKey {
	t.Helper()
	return cryptojob.FromECDSA(w.key, "")
}

func runDB(t *testing.T, path string) (*sql.DB, *consoletable.Table) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	for _, statement := range consoletable.Steps("INTEGER") {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	return db, consoletable.New(consoletable.Dialect{DB: db, Q: func(q string) string { return q }})
}

// verifyConnector checks a signed exchange against the one connector key, by its key id.
func verifyConnector(key *ecdsa.PublicKey, sig baoriegret.Signature, body []byte, now time.Time,
	seen baoriegret.NonceSeen,
) error {
	_, err := baoriegret.VerifyRequest(keySet{cryptojob.FromECDSAPublic(key, "")}, sig, body, now, seen)
	return err
}

type keySet struct{ key cryptojob.PublicKey }

func (k keySet) ByID(id cryptojob.KeyID) (cryptojob.PublicKey, bool) { return k.key, id == k.key.ID }

func newWorld(t *testing.T) *world {
	t.Helper()
	token, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	connector, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	w := &world{t: t, clock: &clock{now: noon}, key: connector}
	w.egret = &fakeEgret{
		token: token, connector: &connector.PublicKey, seen: baoriegret.NewNonceGuard(), codes: map[string]*grant{},
		now: w.clock.Now, snapshot: "7",
	}
	w.db, w.sessions = runDB(t, filepath.Join(t.TempDir(), "run.db"))
	cfg := consoleConfig()
	w.gate = stepup.New(stepup.Config{Environment: environment}, stepup.NewMemoryStore(), w.clock,
		stepup.SignedConfirmations{Issuer: egretURL, Name: "egret", Keys: w.egret.keys})
	w.issuer = egret.New(egret.Options{
		Console: cfg, Keys: w.egret.keys, Key: cryptojob.FromECDSA(connector, ""), Network: w.egret, Now: w.clock.Now,
		Snapshot: func() string { return "5" }, Holder: w.gate,
		Digest: func(id string) (string, error) {
			record, err := w.gate.Bound(context.Background(), id)
			return record.Digest, err
		},
	})
	w.service = console.New(console.Options{
		Console: cfg, Sessions: w.sessions, Public: public, Now: w.clock.Now, Random: rand.Reader,
		Exchanger: w.issuer, Holder: w.gate, Record: func(e console.Event) { w.events = append(w.events, e) },
	})
	return w
}

func consoleConfig() callers.Console {
	return callers.Console{
		Issuer: callers.Issuer{
			Name: "egret", URL: egretURL, Kinds: []string{callers.KindUser}, Kind: callers.IssuerEgret, Person: "sub",
		},
		ClientID: environment, Authorize: egretURL + "/console/sign-in", Token: egretURL + "/api/console/exchange",
		Environment: environment, Company: company, PaneOrigin: paneOrigin, Idle: time.Hour, Absolute: 8 * time.Hour,
	}
}

// browser is one browser's cookie jar against the runtime.
type browser struct {
	cookies map[string]*http.Cookie
}

func newBrowser() *browser {
	return &browser{cookies: map[string]*http.Cookie{}}
}

func (w *world) visit(b *browser, path string) *httptest.ResponseRecorder {
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, public+path, nil)
	for _, cookie := range b.cookies {
		request.AddCookie(cookie)
	}
	answer := httptest.NewRecorder()
	w.service.Handler().ServeHTTP(answer, request)
	for _, cookie := range answer.Result().Cookies() {
		b.cookies[cookie.Name] = cookie
		if cookie.MaxAge < 0 {
			delete(b.cookies, cookie.Name)
		}
	}
	return answer
}

// start begins a sign-in in a browser and gives the address at Egret it is sent to.
func (w *world) start(b *browser, path string) *url.URL {
	w.t.Helper()
	answer := w.visit(b, path)
	location, err := url.Parse(answer.Header().Get("Location"))
	if answer.Code != http.StatusFound || err != nil {
		w.t.Fatalf("the start answered %d", answer.Code)
	}
	return location
}

func (w *world) callback(b *browser, code, state string) *httptest.ResponseRecorder {
	return w.visit(b, console.CallbackPath+"?code="+url.QueryEscape(code)+"&state="+url.QueryEscape(state))
}

// signIn runs the whole flow in a browser and gives the callback's answer.
func (w *world) signIn(b *browser, path string) *httptest.ResponseRecorder {
	location := w.start(b, path)
	code := w.egret.authorise(location)
	return w.callback(b, code, location.Query().Get("state"))
}

func (w *world) sessionRows() int {
	var n int
	_ = w.db.QueryRowContext(context.Background(), `SELECT count(*) FROM console_sessions`).Scan(&n)
	return n
}

func signedInAgain(answer *httptest.ResponseRecorder) bool {
	return answer.Code == http.StatusUnauthorized && strings.Contains(answer.Body.String(), "Sign in again")
}

// attempt starts a sign-in in a fresh browser, has Egret give a code, and takes the started sign-in as the guard kept
// it, so the exchange can be driven directly.
func (w *world) attempt(t *testing.T) (store.ConsolePending, string) {
	t.Helper()
	location := w.start(newBrowser(), console.StartPath)
	code := w.egret.authorise(location)
	started, err := w.sessions.TakeConsolePending(digestOf(location.Query().Get("state")), w.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	return started, code
}
