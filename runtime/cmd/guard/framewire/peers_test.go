package framewire

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// unreachableKeys is a key set address nothing answers on.
const unreachableKeys = "https://egret.invalid/keys"

func documentKeyOf(t *testing.T, public *ecdsa.PublicKey) string {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der)
}

// peersSettings are a callee's settings with Egret's document key pinned and its key set address unreachable.
func peersSettings(t *testing.T, dir string, document, callee *ecdsa.PrivateKey) settings {
	t.Helper()
	signer, err := egret.MarshalKey(callee)
	if err != nil {
		t.Fatal(err)
	}
	return settings{
		PeersList: filepath.Join(dir, "calls-list.jws"), PeersFeed: filepath.Join(dir, "feed", "calls-list.jws"),
		PeersDocumentKey: documentKeyOf(t, &document.PublicKey), PeersDocumentKid: documentKid,
		PeersJWKS: unreachableKeys, PeersIssuer: egretOrigin, PeersEnvironment: calleeEnv,
		PeersAgentKey: "agent-secret", PeersSigner: signer,
	}
}

// refusingFence records which address it was asked for and reaches nothing.
type refusingFence struct{ asked []string }

func (f *refusingFence) fence(name, address string) http.RoundTripper {
	f.asked = append(f.asked, name+" "+address)
	return roundTripper(func(*http.Request) (*http.Response, error) { return nil, errors.New("unreachable") })
}

type roundTripper func(*http.Request) (*http.Response, error)

func (r roundTripper) RoundTrip(request *http.Request) (*http.Response, error) { return r(request) }

// @obligation AC-94
// @obligation AC-99
// @obligation INV-9
// TestAc94PinnedKeyServesTheKeptListAfterARestart proves the list is checked against the pinned document key: with the
// key set address unreachable and the connector's feed gone, a restarted guard verifies the list it kept on disk and
// still lands a listed call and refuses an unlisted one, and the fenced key set is never asked.
func TestAc94PinnedKeyServesTheKeptListAfterARestart(t *testing.T) {
	document, callerKey, calleeKey := newTestKey(t), newTestKey(t), newTestKey(t)
	dir := t.TempDir()
	fence := &refusingFence{}
	in := inputs(t, peersSettings(t, dir, document, calleeKey))
	in.Fence, in.Logger = fence.fence, slog.New(slog.DiscardHandler)
	first, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "feed"), 0o700); err != nil {
		t.Fatal(err)
	}
	connectorSync(t, document, in.Env(PeersFeed), callsList(t, document, &callerKey.PublicKey))
	landed := 0
	expectStatus(t, callerOn(t, first, &landed, callerKey, &calleeKey.PublicKey), callerEnv, http.StatusOK,
		"a listed call before the restart")
	if err := os.Remove(in.Env(PeersFeed)); err != nil {
		t.Fatal(err)
	}
	restarted, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	call := callerOn(t, restarted, &landed, callerKey, &calleeKey.PublicKey)
	expectStatus(t, call, callerEnv, http.StatusOK, "a listed call after a restart with Egret down")
	expectStatus(t, call, "stranger", http.StatusForbidden, "an unlisted call after a restart")
	if landed != 2 || len(fence.asked) != 0 {
		t.Fatalf("landed %d, the key set was asked %v", landed, fence.asked)
	}
}

// @obligation AC-94
// TestPeersListKeys proves where the list's keys come from: a pinned key that does not read is refused, no key and no
// key set is refused, a key set with no fence is refused, and a key set is fetched through the fence named
// peers-list.
func TestPeersListKeys(t *testing.T) {
	document := newTestKey(t)
	base := peersSettings(t, t.TempDir(), document, newTestKey(t))
	with := func(changes settings) Inputs {
		s := settings{}
		for k, v := range base {
			s[k] = v
		}
		for k, v := range changes {
			s[k] = v
		}
		return inputs(t, s)
	}
	refused := map[string]Inputs{
		"a key that is not base64": with(settings{PeersDocumentKey: "not base64!"}),
		"a key that is not DER":    with(settings{PeersDocumentKey: base64.StdEncoding.EncodeToString([]byte("x"))}),
		"no key and no key set":    with(settings{PeersDocumentKey: "", PeersJWKS: ""}),
		"a key set with no fence":  with(settings{PeersDocumentKey: ""}),
	}
	for name, in := range refused {
		if _, err := Build(in); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	fence := &refusingFence{}
	in := with(settings{PeersDocumentKey: ""})
	in.Fence = fence.fence
	if _, err := Build(in); err != nil || len(fence.asked) != 1 || fence.asked[0] != "peers-list "+unreachableKeys {
		t.Fatalf("the key set was not reached through the fence: %v %v", fence.asked, err)
	}
}

// TestThePinnedKeyAnswersItsOwnKidAlone proves the pinned document key answers its key id and refuses any other.
func TestThePinnedKeyAnswersItsOwnKidAlone(t *testing.T) {
	document := newTestKey(t)
	lookup := pinnedKey(documentKid, &document.PublicKey)
	if _, err := lookup("other"); !errors.Is(err, signing.ErrNoKey) {
		t.Fatalf("the pinned key answered another key id: %v", err)
	}
	if key, err := lookup(documentKid); err != nil || key.Public == nil {
		t.Fatalf("the pinned key did not answer its key id: %v", err)
	}
}

// TestAKeptListThatDoesNotVerifyIsLogged proves a kept list refused at start is logged, never dropped silently.
func TestAKeptListThatDoesNotVerifyIsLogged(t *testing.T) {
	dir := t.TempDir()
	in := inputs(t, peersSettings(t, dir, newTestKey(t), newTestKey(t)))
	if err := os.WriteFile(in.Env(PeersList), []byte("not.a.list"), 0o600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	in.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	if _, err := Build(in); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "was not taken") {
		t.Fatalf("a kept list that does not verify was not logged: %s", logs.String())
	}
}
