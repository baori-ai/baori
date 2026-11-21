//go:build dockerproofs

package peers

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

// runtimeOver is one runtime of the proof: a real guard whose front door the inbound route lands calls on, served over
// HTTPS, with its list kept on disk.
type runtimeOver struct {
	guard *guard
	list  *List
	tls   *httptest.Server
}

// standInEgret serves the signed list over HTTPS until it is stopped.
func standInEgret(t *testing.T, token string) *httptest.Server {
	t.Helper()
	egretServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(token))
	}))
	t.Cleanup(egretServer.Close)
	return egretServer
}

func fetchFrom(egretServer *httptest.Server) func() (string, error) {
	return func() (string, error) {
		request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, egretServer.URL+"/calls-list",
			http.NoBody)
		if err != nil {
			return "", err
		}
		response, err := egretServer.Client().Do(request)
		if err != nil {
			return "", err
		}
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != http.StatusOK {
			return "", errors.New("egret answered " + response.Status)
		}
		data, err := io.ReadAll(response.Body)
		return string(data), err
	}
}

// @obligation AC-99
// TestCallWithEgretDown runs a caller runtime and a callee runtime over HTTPS, lets each fetch the signed list from a
// stand-in Egret, stops Egret, restarts the callee's list from disk, and makes one call between agents: it is signed
// both ways, lands on the callee's front door and starts one run.
func TestCallWithEgretDown(t *testing.T) {
	egretKey, callerKey, calleeKey := newKey(t), newKey(t), newKey(t)
	token := signDoc(t, egretKey, grantDoc(7, &callerKey.PublicKey, &calleeKey.PublicKey))
	egretServer := standInEgret(t, token)
	callee := &runtimeOver{guard: newGuard(t)}
	kept := NewFileStore(filepath.Join(t.TempDir(), "calls-list.jws"))
	callerList := newList(t, egretKey, callerEnv, &MemoryStore{})
	for _, list := range []*List{newList(t, egretKey, calleeEnv, kept), callerList} {
		if err := list.Refresh(fetchFrom(egretServer), clock()); err != nil {
			t.Fatalf("fetching the list from the stand-in Egret: %v", err)
		}
	}
	egretServer.Close()
	callee.list = newList(t, egretKey, calleeEnv, kept)
	if err := callee.list.Refresh(fetchFrom(egretServer), clock()); err == nil {
		t.Fatal("the stand-in Egret still answered after it was stopped")
	}
	inbound, err := NewInbound(Inbound{
		Environment: calleeEnv, Signer: calleeKey, AgentKey: agentKeyValue, List: callee.list,
		Front: callee.guard.server.FrontDoor(), Clock: clock, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	callee.guard.server.Mount(Pattern, inbound)
	callee.tls = httptest.NewTLSServer(callee.guard.server.Handler())
	t.Cleanup(callee.tls.Close)
	caller := &Caller{
		Environment: callerEnv, Key: callerKey, Client: callee.tls.Client(), Clock: clock, Nonce: nonces(),
		PeerKey: callerList.KeyOf,
	}
	input := []byte(`{"id":"1","subject":"s","body":"b","orderId":"A-1","customerId":"c"}`)
	reply, err := caller.Call(context.Background(), Peer{Environment: calleeEnv, Address: callee.tls.URL}, refundEntry,
		input, "order-A-1")
	if err != nil || reply.Status != http.StatusAccepted || reply.RunID() == "" {
		t.Fatalf("the call with Egret down gave %d %s, %v", reply.Status, reply.Body, err)
	}
	if got := runsOf(t, callee.guard.store); got != 1 {
		t.Fatalf("the call started %d runs, want 1", got)
	}
}
