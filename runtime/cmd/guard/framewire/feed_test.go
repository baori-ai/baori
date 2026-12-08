package framewire

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policyfeed"
	"github.com/baori-ai/baori/runtime/internal/peers"
)

const (
	callerEnv = "shop-production"
	calleeEnv = "env-1"
	refund    = "support/refunds"
	project   = "P-01M8A2B3C4D5E6F7G8H9J0K1M2"

	egretOrigin = "https://egret.test"
)

// signer is the customer's key that signs the trust policy and the people documents.
type signer struct {
	id      string
	private *ecdsa.PrivateKey
	spki    string
}

func newSigner(t *testing.T) signer {
	t.Helper()
	private := newTestKey(t)
	der, err := x509.MarshalPKIXPublicKey(private.Public())
	if err != nil {
		t.Fatal(err)
	}
	return signer{id: chain.DigestOf(der), private: private, spki: base64.StdEncoding.EncodeToString(der)}
}

func bundleOf(t *testing.T, pt dsse.PayloadType, payload []byte, key signer) []byte {
	t.Helper()
	digest := sha256.Sum256(dsse.PAE(string(pt), payload))
	sig, err := ecdsa.SignASN1(rand.Reader, key.private, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"mediaType": dsse.BundleMediaType, "dsseEnvelope": dsse.Envelope{
		PayloadType: string(pt), Payload: base64.StdEncoding.EncodeToString(payload),
		Signatures: []dsse.Signature{{KeyID: key.id, Sig: base64.StdEncoding.EncodeToString(sig)}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// feedSpec is what a test puts in a policy feed.
type feedSpec struct {
	environment string
	sequence    int64
	feedSeq     int64
	people      []string
	domains     []string
	systems     []contract.TrustPolicyEnvironmentsValueReachSystemsItem
	runs        int64
	calls       []contract.TrustPolicyCallsItem
}

// feed is a signed policy feed as the connector writes it.
func feed(t *testing.T, key signer, spec feedSpec) policyfeed.Feed {
	t.Helper()
	environment := spec.environment
	if environment == "" {
		environment = calleeEnv
	}
	people, err := json.Marshal(contract.PeopleDocument{
		ContractVersion: "1", Environment: environment, IssuedAt: "2026-11-26T09:00:00Z", People: spec.people,
		Project: project,
	})
	if err != nil {
		t.Fatal(err)
	}
	runs := spec.runs
	if runs == 0 {
		runs = 100
	}
	policy := contract.TrustPolicy{
		DocType: "baori.trust-policy", SchemaVersion: "1.0.0", Project: project, Sequence: spec.sequence,
		CreatedAt: "2026-11-26T09:00:00Z", ExpiresAt: "2027-11-26T09:00:00Z", Calls: spec.calls,
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{environment: {
			Rules: "test", MaxRunsPerDay: runs, Reach: contract.TrustPolicyEnvironmentsValueReach{
				PeopleDocument: contract.Digest(chain.DigestOf(people)), Domains: spec.domains, Systems: spec.systems,
			},
		}},
		Keys: []contract.TrustPolicyKeysItem{{
			Algorithm: "ecdsa-p256-sha256", KeyID: contract.Digest(key.id), PublicKey: key.spki,
			Person: "01J8A2B3C4D5E6F7G8H9J0K1M2", Presence: true, Scope: []string{chain.ScopeTest, chain.ScopeStrict},
		}},
	}
	payload, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	return policyfeed.Feed{
		Version: policyfeed.Version, PolicyDigest: chain.DigestOf(payload), PolicySequence: spec.sequence,
		FeedSequence: spec.feedSeq, WrittenAt: at().Add(-time.Minute),
		PolicyBundle: bundleOf(t, dsse.PayloadTypeTrustPolicy, payload, key),
		People:       map[string][]byte{environment: bundleOf(t, dsse.PayloadTypePeopleDocument, people, key)},
	}
}

// shopMayCall is the policy's call letting the caller call refund, naming the caller's key (base64 DER SPKI).
func shopMayCall(t *testing.T, caller *ecdsa.PrivateKey) []contract.TrustPolicyCallsItem {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(&caller.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return []contract.TrustPolicyCallsItem{{
		CallerEnvironment: callerEnv, CalleeEnvironment: calleeEnv, Entries: []string{"/" + refund},
		CallerKey: base64.StdEncoding.EncodeToString(der),
	}}
}

// peersSettings are a callee's settings: the feed, its own signing key and the agent key. The caller's key comes from
// the policy's call alone.
func peersSettings(t *testing.T, dir string, _, callee *ecdsa.PrivateKey) settings {
	t.Helper()
	return settings{
		PolicyFeedPath: filepath.Join(dir, "policy-feed.json"), PeersEnvironment: calleeEnv,
		PeersAgentKey: "agent-secret", PeersSigner: signerKeyOf(t, callee),
	}
}

// @obligation UE-33
// @obligation AC-46
// TestUE33CallsComeOnlyFromTheVerifiedPolicyFeed proves the path end to end: with no feed every call is refused; once
// the connector writes a feed whose signed policy lists the call, the listed caller's signed call lands and an unlisted
// one is refused; a feed that goes missing, is not private, does not verify or is older closes the calls again, and the
// guard logs the digest it accepted.
//
//nolint:funlen // one scenario, read top to bottom
func TestUE33CallsComeOnlyFromTheVerifiedPolicyFeed(t *testing.T) {
	key, callerKey, calleeKey := newSigner(t), newTestKey(t), newTestKey(t)
	dir := t.TempDir()
	in := inputs(t, peersSettings(t, dir, callerKey, calleeKey))
	var logs bytes.Buffer
	in.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	previous := slog.Default()
	slog.SetDefault(in.Logger)
	t.Cleanup(func() { slog.SetDefault(previous) })
	w, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	landed := 0
	call := callerOn(t, w, &landed, callerKey, &calleeKey.PublicKey)
	expectStatus(t, call, callerEnv, http.StatusServiceUnavailable, "a call with no feed")

	path := in.Env(PolicyFeedPath)
	good := feed(t, key, feedSpec{sequence: 5, feedSeq: 9, calls: shopMayCall(t, callerKey)})
	if err := policyfeed.Write(path, good); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, call, callerEnv, http.StatusOK, "a listed call")
	expectStatus(t, call, "stranger", http.StatusForbidden, "an unlisted call")
	if landed != 1 || !strings.Contains(logs.String(), good.PolicyDigest) {
		t.Fatalf("landed %d, and the log said %s", landed, logs.String())
	}

	older := feed(t, key, feedSpec{sequence: 4, feedSeq: 10, calls: shopMayCall(t, callerKey)})
	if err := policyfeed.Write(path, older); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, call, callerEnv, http.StatusServiceUnavailable, "a call on an older feed")

	spec := feedSpec{sequence: 6, feedSeq: 11, calls: shopMayCall(t, callerKey)}
	if err := policyfeed.Write(path, feed(t, key, spec)); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, call, callerEnv, http.StatusOK, "a call on a newer feed")

	if err := os.Chmod(path, 0o644); err != nil { //nolint:gosec // the mode the reader refuses
		t.Fatal(err)
	}
	expectStatus(t, call, callerEnv, http.StatusServiceUnavailable, "a call on a feed that is not private")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, call, callerEnv, http.StatusServiceUnavailable, "a call with the feed gone")
	if landed != 2 {
		t.Fatalf("calls landed %d times, want 2", landed)
	}
}

// @obligation UE-33
// @obligation AC-46
func TestUE33AFeedWithNoCallsAdmitsNoCall(t *testing.T) {
	key, callerKey, calleeKey := newSigner(t), newTestKey(t), newTestKey(t)
	in := inputs(t, peersSettings(t, t.TempDir(), callerKey, calleeKey))
	in.Logger = slog.New(slog.DiscardHandler)
	if err := policyfeed.Write(in.Env(PolicyFeedPath), feed(t, key, feedSpec{sequence: 1, feedSeq: 1})); err != nil {
		t.Fatal(err)
	}
	w, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	landed := 0
	expectStatus(t, callerOn(t, w, &landed, callerKey, &calleeKey.PublicKey), callerEnv, http.StatusForbidden,
		"a call the policy does not list")
	if landed != 0 {
		t.Fatal("an unlisted call landed")
	}
}

// @obligation UE-33
//
//nolint:gocyclo,funlen // one scenario, read top to bottom
func TestUE33TheFeedIsReadAgainOnlyWhenItChangedOrARefusedOneIsDueItsRetry(t *testing.T) {
	key := newSigner(t)
	path := filepath.Join(t.TempDir(), "policy-feed.json")
	if err := os.WriteFile(path, []byte("not a feed"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := at()
	in := Inputs{
		Env: settings{PolicyFeedPath: path}.env, Now: func() time.Time { return now }, Logger: slog.New(slog.DiscardHandler),
	}
	f := NewPolicyFeed(in)
	if _, ok := f.Current(); ok || f.retry.IsZero() {
		t.Fatal("a feed that does not decode was taken or set no retry")
	}
	retry := f.retry
	now = now.Add(time.Second)
	f.Current()
	if f.retry != retry {
		t.Fatal("a refused feed was read again inside the minute")
	}
	now = now.Add(retryRefused)
	f.Current()
	if !f.retry.After(retry) {
		t.Fatal("a refused feed was not read again after the minute")
	}
	if err := policyfeed.Write(path, feed(t, key, feedSpec{sequence: 1, feedSeq: 1})); err != nil {
		t.Fatal(err)
	}
	if verified, ok := f.Current(); !ok || verified.Sequence != 1 {
		t.Fatalf("a good feed was %+v %v", verified, ok)
	}
	held := f.held
	f.Current()
	if f.held != held {
		t.Fatal("an unchanged feed was read again")
	}
	if NewPolicyFeed(Inputs{Env: settings{}.env}) != nil {
		t.Fatal("no feed setting gave a feed")
	}
	var none *PolicyFeed
	if _, ok := none.Current(); ok {
		t.Fatal("no feed was open")
	}
	missing := NewPolicyFeed(Inputs{Env: settings{PolicyFeedPath: path + ".gone"}.env, Now: at})
	missing.Current()
	if missing.open || !missing.missed {
		t.Fatal("a missing feed was open or not noted")
	}
}

// oneKey is a key set holding one key, found by its own id.
type oneKey struct{ key cryptojob.PublicKey }

func (o oneKey) ByID(id cryptojob.KeyID) (cryptojob.PublicKey, bool) { return o.key, id == o.key.ID }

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
	nonce := nextNonce()
	return func(env string) (peers.Reply, error) {
		caller := &peers.Caller{
			Environment: env, Key: cryptojob.FromECDSA(key, ""), Client: server.Client(), Clock: at, Nonce: nonce,
			PeerKey: func(string) (cryptojob.PublicKeys, bool) { return oneKey{cryptojob.FromECDSAPublic(callee, "")}, true },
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

func (*muxServer) SignedIn(*http.Request) (callers.Person, bool) { return callers.Person{}, false }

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
