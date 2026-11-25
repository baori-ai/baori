package outbound

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/peers"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	shop      = "shop-production"
	desk      = "desk-production"
	issuer    = "https://egret.example"
	kid       = "document-1"
	agentKey  = "outbound-test-agent-key-not-a-secret"
	connected = "desk"
)

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func jwkOf(public *ecdsa.PublicKey) json.RawMessage {
	raw, _ := public.Bytes()
	encoded, _ := json.Marshal(map[string]string{
		"kty": "EC", "crv": "P-256",
		"x": base64.RawURLEncoding.EncodeToString(raw[1:33]), "y": base64.RawURLEncoding.EncodeToString(raw[33:]),
	})
	return encoded
}

func listFor(t *testing.T, document *ecdsa.PrivateKey, environment, envelope string) *peers.List {
	t.Helper()
	keys := func(asked string) (signing.JWK, error) {
		if asked != kid {
			return signing.JWK{}, signing.ErrRefused
		}
		return signing.JWK{Public: document.Public()}, nil
	}
	list, err := peers.NewList(peers.ListConfig{
		Keys: keys, Issuer: issuer, Environment: environment, Store: &peers.MemoryStore{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := list.Offer(envelope, time.Now()); err != nil {
		t.Fatal(err)
	}
	return list
}

// front is the callee's front door: it starts one run per idempotency key and answers a repeat with the kept answer.
type front struct {
	mu     sync.Mutex
	runs   map[string]bool
	status int
	body   string
}

func (f *front) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := r.Header.Get(door.IdempotencyKey)
	if f.runs[key] {
		w.Header().Set(door.Replayed, "true")
	}
	f.runs[key] = true
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Location", "/elsewhere")
	w.WriteHeader(f.status)
	_, _ = w.Write([]byte(f.body))
}

// bench is a caller runtime's seam and a callee runtime's inbound route behind HTTPS, holding one signed list that
// lets shop call desk's refund entry only.
type bench struct {
	seam  *Seam
	front *front
	sent  *int
	tls   *httptest.Server
}

// benchList is the list Egret signs for the bench, a DSSE envelope with the calls-list payload type: shop may call
// desk's refund entry, and desk is named so shop checks its replies.
func benchList(t *testing.T, document, shopKey, deskKey *ecdsa.PrivateKey) string {
	t.Helper()
	signer, err := dsse.NewSigner(kid, dsse.SchemeECDSAP256SHA256, document)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := egret.SignDocument(signer, dsse.PayloadTypeC9CallsList, peers.Document{
		Issuer: issuer, Freshness: egret.NewFreshness(time.Now(), time.Hour, 1), ContractVersion: peers.ContractVersion,
		Entries: []peers.Entry{
			{
				CallerEnvironment: shop, CallerKey: jwkOf(&shopKey.PublicKey), CalleeEnvironment: desk,
				Entries: []string{"refund"},
			},
			{
				CallerEnvironment: desk, CallerKey: jwkOf(&deskKey.PublicKey), CalleeEnvironment: shop,
				Entries: []string{},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(envelope)
}

func newBench(t *testing.T) *bench {
	t.Helper()
	document, shopKey, deskKey := newKey(t), newKey(t), newKey(t)
	envelope := benchList(t, document, shopKey, deskKey)
	b := &bench{front: &front{runs: map[string]bool{}, status: http.StatusOK, body: `{"runId":"run-1"}`}, sent: new(int)}
	inbound, err := peers.NewInbound(peers.Inbound{
		Environment: desk, Signer: deskKey, AgentKey: agentKey, List: listFor(t, document, desk, envelope), Front: b.front,
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(peers.Pattern, inbound)
	b.tls = httptest.NewTLSServer(mux)
	t.Cleanup(b.tls.Close)
	table := &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		connected: {Driver: Driver, Settings: map[string]any{"url": b.tls.URL, "environment": desk}},
		"mail":    {Driver: "http"},
	}}
	b.seam = &Seam{
		Table: table, List: listFor(t, document, shop, envelope), Environment: shop, Key: shopKey,
		Network: func(string, connections.Server) http.RoundTripper {
			return counted{next: b.tls.Client().Transport, sent: b.sent}
		},
	}
	return b
}

type counted struct {
	next http.RoundTripper
	sent *int
}

func (c counted) RoundTrip(r *http.Request) (*http.Response, error) {
	*c.sent++
	return c.next.RoundTrip(r)
}

func tool(entry string) connections.Tool {
	return connections.Tool{
		Connection: connected, Source: connections.SourceOpenAPI, Access: "write", Method: "POST",
		Path: peers.Prefix + entry, Input: json.RawMessage(`{"type":"object"}`), Output: json.RawMessage(`{"type":"object"}`),
	}
}

func run(b *bench, entry, operation string) (any, error) {
	ctx := connector.WithOperation(context.Background(), operation)
	return (&connector.Live{Peers: b.seam}).Call(ctx, tool(entry), map[string]any{"orderId": "A-1"})
}

func expectStated(t *testing.T, err error, what string) *connector.Failure {
	t.Helper()
	var failure *connector.Failure
	if !errors.As(err, &failure) {
		t.Fatalf("%s gave %v, want a stated failure", what, err)
	}
	return failure
}

// refusedBefore expects a call to be a stated failure, refused before it could start a run.
func refusedBefore(t *testing.T, b *bench, operation, what string) {
	t.Helper()
	_, err := run(b, "refund", operation)
	_ = expectStated(t, err, what)
}

// @obligation AC-96
// @obligation AC-97
// TestAc96GuardCallIsSignedAndARetryStartsOneRun proves the guard's outbound seam carries a run's call to another
// runtime's inbound route over HTTPS, signed, with the step's operation id as its idempotency key, so a retry of the
// same step lands once and is answered as a replay.
func TestAc96GuardCallIsSignedAndARetryStartsOneRun(t *testing.T) {
	b := newBench(t)
	first, err := run(b, "refund", "op-1")
	if err != nil {
		t.Fatal(err)
	}
	again, err := run(b, "refund", "op-1")
	if err != nil {
		t.Fatal(err)
	}
	output, _ := first.(map[string]any)
	if output["runId"] != "run-1" || len(b.front.runs) != 1 || !b.front.runs["peer:"+shop+":op-1"] {
		t.Fatalf("first %v, again %v, runs %v", first, again, b.front.runs)
	}
	b.front.status, b.front.body = http.StatusAccepted, `{"runId":"run-2"}`
	accepted, err := run(b, "refund", "op-2")
	if output, _ := accepted.(map[string]any); err != nil || output["accepted"] != true {
		t.Fatalf("a 202 gave %v %v", accepted, err)
	}
}

// @obligation AC-93
// TestAc93CallerRefusesACalleeOffItsList proves the caller's guard checks the signed list itself: an entry the list
// does not let this runtime call is refused before anything is sent, and a guard with no calls set up refuses every
// agent tool rather than sending it unsigned.
func TestAc93CallerRefusesACalleeOffItsList(t *testing.T) {
	b := newBench(t)
	_, err := run(b, "cancel", "op-1")
	if failure := expectStated(t, err, "an unlisted entry"); !strings.Contains(failure.Message, "does not let") ||
		*b.sent != 0 {
		t.Fatalf("an unlisted entry gave %q after %d requests", failure.Message, *b.sent)
	}
	off := &Seam{Table: b.seam.Table}
	if !off.Handles(tool("refund")) || off.Handles(connections.Tool{Connection: "mail"}) {
		t.Fatal("the seam handles only agent connections")
	}
	_, err = (&connector.Live{Peers: off}).Call(context.Background(), tool("refund"), nil)
	if failure := expectStated(t, err, "a guard with no calls set up"); !strings.Contains(failure.Message,
		"BAORI_PEERS_LIST") {
		t.Fatalf("an unset guard said %q", failure.Message)
	}
}

// @obligation AC-95
// TestSeamRefusalsAndUnknownOutcomes proves which calls are stated failures and which leave the outcome unknown: no
// idempotency key and a plain http address are refused before sending, the callee's signed refusal is stated in its
// untrusted words, and a callee error or an unreachable callee is unknown, so a write parks and retries the same key.
func TestSeamRefusalsAndUnknownOutcomes(t *testing.T) {
	b := newBench(t)
	refusedBefore(t, b, "", "no idempotency key")
	b.front.status, b.front.body = http.StatusNotFound, `not json`
	_, err := run(b, "refund", "op-3")
	if failure := expectStated(t, err, "a callee refusal"); !failure.Untrusted {
		t.Fatal("the callee's refusal is in its own words")
	}
	b.front.status = http.StatusFound
	refusedBefore(t, b, "op-8", "a redirect")
	ctx := connector.WithOperation(context.Background(), "op-9")
	if _, err := b.seam.Run(ctx, tool("refund"), map[string]any{"bad": make(chan int)}); err == nil {
		t.Fatal("an input that cannot be sent was sent")
	}
	b.front.status = http.StatusBadGateway
	if _, err := run(b, "refund", "op-4"); err == nil || errors.As(err, new(*connector.Failure)) {
		t.Fatalf("a callee error gave %v, want an unknown outcome", err)
	}
	b.front.status = http.StatusOK
	output, err := b.seam.Run(connector.WithOperation(context.Background(), "op-5"), tool("refund"), nil)
	if text, _ := output.(map[string]any); err != nil || text["text"] != "not json" {
		t.Fatalf("a plain answer gave %v %v", output, err)
	}
	b.tls.Close()
	if _, err := run(b, "refund", "op-6"); err == nil || errors.As(err, new(*connector.Failure)) {
		t.Fatalf("an unreachable callee gave %v, want an unknown outcome", err)
	}
	b.seam.Table.Connections[connected] = connections.Connection{
		Driver: Driver, Settings: map[string]any{"url": "http://desk.example", "environment": desk},
	}
	refusedBefore(t, b, "op-7", "a plain http address")
}

// TestCallableListsAgentToolsLive proves doctor and the reach list show an agent tool as called live by the guard.
func TestCallableListsAgentToolsLive(t *testing.T) {
	table := &connections.Table{Connections: map[string]connections.Connection{
		connected: {Driver: Driver, Hosts: []string{"desk.example"}},
	}}
	tools := &connections.Tools{Tools: map[string]connections.Tool{"desk/refund": tool("refund")}}
	lines := connector.Callable(table, tools)
	if len(lines) != 1 || !lines[0].Live || lines[0].Hosts[0] != "desk.example" {
		t.Fatalf("callable gave %+v", lines)
	}
	if first, second := randomNonce(), randomNonce(); first == second || len(first) != 32 {
		t.Fatalf("the nonces %s and %s", first, second)
	}
}
