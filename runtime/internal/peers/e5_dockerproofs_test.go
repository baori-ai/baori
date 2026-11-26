//go:build dockerproofs

package peers

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

// runtimeOver is one runtime of the proof: a real guard whose front door the inbound route lands calls on, served over
// HTTPS, with the calls of the policy feed.
type runtimeOver struct {
	guard *guard
	list  *List
	tls   *httptest.Server
}

// @obligation AC-99 UE-33
// TestCallWithEgretDown runs a caller runtime and a callee runtime over HTTPS, each holding the calls of its verified
// policy feed with no Egret running, and makes one call between agents: it is signed both ways, lands on the callee's
// front door and starts one run.
func TestCallWithEgretDown(t *testing.T) {
	callerKey, calleeKey := newKey(t), newKey(t)
	keys := ring{callerEnv: &callerKey.PublicKey, calleeEnv: &calleeKey.PublicKey}
	callee := &runtimeOver{guard: newGuard(t), list: newList(t, calleeEnv)}
	callerList := newList(t, callerEnv)
	for _, list := range []*List{callee.list, callerList} {
		if err := list.Set(grantCalls(keys), 7); err != nil {
			t.Fatal(err)
		}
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
