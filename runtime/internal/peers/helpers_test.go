package peers

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	callerEnv   = "shop-production"
	calleeEnv   = "desk-production"
	refundEntry = "support/refunds"
)

// fixedUnix is the one time every peers test reads.
const fixedUnix = 1_800_000_000

func clock() time.Time { return time.Unix(fixedUnix, 0) }

func newKey(t *testing.T) cryptojob.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return cryptojob.FromECDSA(key, "")
}

// sameKey says whether the key set holds exactly want under its own id.
func sameKey(keys cryptojob.PublicKeys, want cryptojob.PublicKey) bool {
	got, ok := keys.ByID(want.ID)
	return ok && bytes.Equal(got.Bytes, want.Bytes)
}

// ring is the runtime keys the policy's calls name, one per environment.
type ring map[string]cryptojob.PublicKey

// spki is the caller_key of a key: the base64 of its DER SPKI.
func spki(key cryptojob.PublicKey) string {
	return base64.StdEncoding.EncodeToString(key.Bytes)
}

// grantCalls is the policy's calls letting the caller call the refund entry of the callee, under the caller's key in
// the ring, and the callee's own call naming its key and no entry, so a caller checks its replies. An environment with
// no key in the ring names a key that is not one.
func grantCalls(keys ring) []contract.TrustPolicyCallsItem {
	keyOf := func(environment string) string {
		if key, ok := keys[environment]; ok {
			return spki(key)
		}
		return "not a key"
	}
	return []contract.TrustPolicyCallsItem{
		{
			CallerEnvironment: callerEnv, CalleeEnvironment: calleeEnv, Entries: []string{"/" + refundEntry},
			CallerKey: keyOf(callerEnv),
		},
		{CallerEnvironment: calleeEnv, CalleeEnvironment: callerEnv, Entries: []string{}, CallerKey: keyOf(calleeEnv)},
	}
}

func newList(t *testing.T, environment string) *List {
	t.Helper()
	list, err := NewList(ListConfig{Environment: environment, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func nonces() func() string {
	var next atomic.Int64
	return func() string { return "nonce-" + strconv.FormatInt(next.Add(1), 10) }
}

// pair is a caller runtime and a callee runtime over HTTPS, holding the calls of one policy feed.
type pair struct {
	caller *Caller
	callee *Inbound
	list   *List
	keys   ring
	peer   Peer
	tls    *httptest.Server
}

func newPair(t *testing.T, front http.Handler, logger *slog.Logger) *pair {
	t.Helper()
	p := &pair{}
	callerKey, calleeKey := newKey(t), newKey(t)
	p.keys = ring{callerEnv: callerKey.Public(), calleeEnv: calleeKey.Public()}
	p.list = newList(t, calleeEnv)
	if err := p.list.Set(grantCalls(p.keys), 1); err != nil {
		t.Fatal(err)
	}
	inbound, err := NewInbound(Inbound{
		Environment: calleeEnv, Signer: calleeKey, AgentKey: agentKeyValue, List: p.list, Front: front,
		Clock: clock, Logger: logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	p.callee = inbound
	mux := http.NewServeMux()
	mux.Handle(Pattern, inbound)
	p.tls = httptest.NewTLSServer(mux)
	t.Cleanup(p.tls.Close)
	p.peer = Peer{Environment: calleeEnv, Address: p.tls.URL}
	p.caller = &Caller{
		Environment: callerEnv, Key: callerKey, Client: p.tls.Client(), Clock: clock, Nonce: nonces(),
		PeerKey: p.list.KeyOf,
	}
	return p
}

func (p *pair) call(t *testing.T, key string) (Reply, error) {
	t.Helper()
	input := `{"id":"1","subject":"s","body":"b","orderId":"A-1","customerId":"c"}`
	return p.caller.Call(context.Background(), p.peer, refundEntry, []byte(input), key)
}

// agentKeyValue is the value of the test callee's agent key, which only the inbound route presents.
const agentKeyValue = "peers-test-agent-key-not-a-secret"

const routed = `{"entries":1,"routes":[` +
	`{"kind":"http","address":"/support/refunds","agent":"refund","file":"entries/agents.ts","group":"support",` +
	`"auth":{"kind":"api-key","scope":"support"},"public":false,"rateLimit":{"count":600,"per":"min"}}]}`

type instantClock struct{}

func (instantClock) Now() time.Time { return clock() }

func (instantClock) Sleep(context.Context, time.Duration) error { return nil }

// guard is a real guard over the example refund plan with the agent key in its keys file, whose front door the
// inbound route lands calls on, and whose runs are held at their first step until the test ends.
type guard struct {
	server *server.Server
	store  store.Store
	door   *door.Door
	worker *workertest.Stub
}

func newGuard(t *testing.T) *guard {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../../packages/contract/examples/refund"), "plan.json")
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	keyLine := `{"keys":[{"name":"` + door.AgentPrefix + `peers","hash":"` + keys.Hash(agentKeyValue) +
		`","permissions":["support:*"]}]}`
	writeFile(t, filepath.Join(folder, "keys.json"), keyLine)
	writeFile(t, filepath.Join(folder, "entries.json"), routed)
	source := entries.NewSource(filepath.Join(folder, "entries.json"))
	table, err := source.Read()
	if err != nil {
		t.Fatal(err)
	}
	source.Set(table)
	g := &guard{store: storetest.Open(t), worker: workertest.New()}
	logger := slog.New(slog.DiscardHandler)
	hub := events.NewHub()
	run := engine.New(engine.Options{
		Store: g.store, Worker: g.worker, Hub: hub, Clock: instantClock{}, Logger: logger,
	})
	t.Cleanup(run.Close)
	g.holdRuns(t)
	plans := server.NewPlans(fstest.MapFS{"refund.json": {Data: data}}, run.Check)
	if err := plans.Reload(); err != nil {
		t.Fatal(err)
	}
	g.door = &door.Door{Keys: keys.NewStore(filepath.Join(folder, "keys.json")), Limiter: door.NewLimiter()}
	g.server = server.New(server.Options{
		Engine: run, Store: g.store, Hub: hub, Plans: plans, Logger: logger, Entries: source, Door: g.door,
		Clock: instantClock{}, AllowRemote: true,
	})
	return g
}

// holdRuns keeps every run of the guard at its first step until the test ends, so a call is answered while its run is
// still in flight whatever the scheduler does.
func (g *guard) holdRuns(t *testing.T) {
	t.Helper()
	released := make(chan struct{})
	t.Cleanup(func() { close(released) })
	g.worker.On("customerNotes", workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
		<-released
		return wire.MapResponse{}, nil
	}})
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runsOf(t *testing.T, s store.Store) int {
	t.Helper()
	runs, err := s.Runs("")
	if err != nil {
		t.Fatal(err)
	}
	return len(runs)
}
