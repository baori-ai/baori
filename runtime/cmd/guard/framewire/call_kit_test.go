package framewire

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/peers"
)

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

func (m *muxServer) FrontDoor() http.Handler { return m.front }

func (*muxServer) MayReadRun(*http.Request, string) bool { return true }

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
