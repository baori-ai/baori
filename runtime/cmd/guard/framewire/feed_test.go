package framewire

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/peers"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	documentKid = "egret-1"
	callerEnv   = "shop-production"
	calleeEnv   = "env-1"
	refund      = "support/refunds"
	egretOrigin = "https://egret.test"
)

type syncClock struct{}

func (syncClock) Now() time.Time                             { return at() }
func (syncClock) Sleep(context.Context, time.Duration) error { return nil }

func publishedJWK(kid string, public *ecdsa.PublicKey) map[string]string {
	raw, _ := public.Bytes()
	return map[string]string{
		"kty": "EC", "crv": "P-256", "kid": kid,
		"x": base64.RawURLEncoding.EncodeToString(raw[1:33]), "y": base64.RawURLEncoding.EncodeToString(raw[33:]),
	}
}

// callsList is the who-may-call-whom list Egret signs: a DSSE envelope with the calls-list payload type.
func callsList(t *testing.T, document *ecdsa.PrivateKey, caller *ecdsa.PublicKey) string {
	t.Helper()
	jwk, _ := json.Marshal(publishedJWK("", caller))
	signer, err := dsse.NewSigner(documentKid, dsse.SchemeECDSAP256SHA256, document)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := egret.SignDocument(signer, dsse.PayloadTypeC9CallsList, peers.Document{
		Issuer: egretOrigin, Freshness: egret.NewFreshness(at().Add(-time.Minute), time.Hour, 1),
		ContractVersion: peers.ContractVersion,
		Entries: []peers.Entry{{
			CallerEnvironment: callerEnv, CallerKey: jwk, CalleeEnvironment: calleeEnv, Entries: []string{"/" + refund},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(envelope)
}

// connectorSync is the connector's apply pipeline taking one sync reply that carries the calls list, handing it to
// the feed file the guard reads.
func connectorSync(t *testing.T, document *ecdsa.PrivateKey, feedPath, token string) {
	t.Helper()
	store := &egret.MemoryStore{}
	_ = store.Save(egret.State{Trust: egret.Confirmed})
	pipeline := &apply.Pipeline{
		Pinned: egret.NewPinned(nil, map[string]crypto.PublicKey{documentKid: document.Public()}), Store: store,
		Clock: syncClock{}, Environment: calleeEnv, Calls: peers.NewFileStore(feedPath),
	}
	outcomes := pipeline.Apply(context.Background(), egret.Reply{Calls: token})
	if len(outcomes) != 1 || outcomes[0].Code != apply.CodeApplied {
		t.Fatalf("the connector did not apply the calls list: %+v", outcomes)
	}
}

// @obligation AC-94
// TestCallsListArrivesThroughTheConnectorSync proves the path end to end: with no verified list every call is refused;
// the connector verifies the list a sync reply carries and hands it over; the guard offers it to its calls list once,
// and a listed caller's signed call then lands on the front door while an unlisted one is still refused.
func TestCallsListArrivesThroughTheConnectorSync(t *testing.T) {
	document, callerKey, calleeKey := newTestKey(t), newTestKey(t), newTestKey(t)
	dir := t.TempDir()
	in := inputs(t, peersSettings(t, dir, document, calleeKey))
	in.Logger = slog.New(slog.DiscardHandler)
	w, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	landed := 0
	call := callerOn(t, w, &landed, callerKey, &calleeKey.PublicKey)
	expectStatus(t, call, callerEnv, http.StatusServiceUnavailable, "a call with no verified list")
	if err := os.MkdirAll(filepath.Join(dir, "feed"), 0o700); err != nil {
		t.Fatal(err)
	}
	connectorSync(t, document, in.Env(PeersFeed), callsList(t, document, &callerKey.PublicKey))
	expectStatus(t, call, callerEnv, http.StatusOK, "a listed call")
	if landed != 1 {
		t.Fatalf("the listed call landed %d times", landed)
	}
	expectStatus(t, call, "stranger", http.StatusForbidden, "an unlisted call")
	if kept, _ := peers.NewFileStore(in.Env(PeersList)).Load(); kept == "" {
		t.Fatal("the verified list was not kept for a restart with Egret down")
	}
}

func TestFeedRetriesARefusedListAfterAMinute(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "feed.jws")
	if err := os.WriteFile(path, []byte("not.a.list"), 0o600); err != nil {
		t.Fatal(err)
	}
	list, err := peers.NewList(peers.ListConfig{
		Keys: func(string) (signing.JWK, error) { return signing.JWK{}, signing.ErrRefused }, Environment: calleeEnv,
		Store: &peers.MemoryStore{},
	})
	if err != nil {
		t.Fatal(err)
	}
	now := at()
	in := Inputs{
		Env: settings{PeersFeed: path}.env, Now: func() time.Time { return now }, Logger: slog.New(slog.DiscardHandler),
	}
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	fed, ok := feedOf(in, list, next).(*feed)
	if !ok {
		t.Fatal("a feed setting gave no feed")
	}
	fed.offer()
	if fed.retry.IsZero() {
		t.Fatal("a refused list set no retry")
	}
	retry := fed.retry
	now = now.Add(time.Second)
	fed.offer()
	if fed.retry != retry {
		t.Fatal("a refused list was offered again inside the minute")
	}
	now = now.Add(retryRefused)
	fed.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", http.NoBody))
	if !fed.retry.After(retry) {
		t.Fatal("a refused list was not offered again after the minute")
	}
}

func TestFeedWithNoFileOrAnUnreadableOneOffersNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "feed.jws")
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	if feedOf(Inputs{Env: settings{}.env}, nil, next) == nil {
		t.Fatal("no feed setting dropped the route")
	}
	fed := &feed{path: path, now: at, logger: slog.New(slog.DiscardHandler), next: next}
	fed.offer()
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	fed.offer()
	if !fed.seen.IsZero() || !fed.retry.IsZero() {
		t.Fatal("a missing or unreadable feed was taken")
	}
}

// callerOn mounts the wired routes on an HTTPS server whose front door counts what lands, and gives a call from an
// environment signed with the caller key.
func callerOn(t *testing.T, w Wired, landed *int, key *ecdsa.PrivateKey, callee *ecdsa.PublicKey,
) func(string) (peers.Reply, error) {
	t.Helper()
	front := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*landed++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	mux := http.NewServeMux()
	w.Mount(&muxServer{mux: mux, front: front})
	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)
	return func(env string) (peers.Reply, error) {
		caller := &peers.Caller{
			Environment: env, Key: key, Client: server.Client(), Clock: at, Nonce: nextNonce(),
			PeerKey: func(string) (*ecdsa.PublicKey, bool) { return callee, true },
		}
		return caller.Call(context.Background(), peers.Peer{Environment: calleeEnv, Address: server.URL}, refund,
			[]byte(`{}`), "idem-"+env)
	}
}

func expectStatus(t *testing.T, call func(string) (peers.Reply, error), env string, want int, what string) {
	t.Helper()
	if reply, err := call(env); err != nil || reply.Status != want {
		t.Fatalf("%s answered %+v %v, want %d", what, reply, err, want)
	}
}

type muxServer struct {
	mux   *http.ServeMux
	front http.Handler
}

func (m *muxServer) Mount(pattern string, h http.Handler) { m.mux.Handle(pattern, h) }
func (m *muxServer) FrontDoor() http.Handler              { return m.front }
func (*muxServer) MayReadRun(*http.Request, string) bool  { return true }

func nextNonce() func() string {
	n := 0
	return func() string {
		n++
		return "nonce-" + time.Unix(int64(n), 0).UTC().Format("150405")
	}
}

func newTestKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}
