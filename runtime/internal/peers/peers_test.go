package peers

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/events"
)

// counting is a front door that counts the calls reaching it and answers each with a started run.
type counting struct {
	reached atomic.Int64
	last    atomic.Pointer[http.Request]
}

func (c *counting) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.reached.Add(1)
	c.last.Store(r)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_, _ = w.Write([]byte(`{"runId":"run-1","follow":{"status":"/api/runs/run-1","events":"/api/runs/run-1/events"}}`))
}

func quiet() *slog.Logger { return slog.New(slog.DiscardHandler) }

// @obligation AC-93
func TestCallerNotOnListRefused(t *testing.T) {
	front := &counting{}
	p := newPair(t, front, quiet())
	p.caller.Environment = "stranger-production"
	reply, err := p.call(t, "k-1")
	if err != nil || reply.Status != http.StatusForbidden || !strings.Contains(string(reply.Body), NotListedSentence) {
		t.Fatalf("an unlisted caller environment got %d %s, %v", reply.Status, reply.Body, err)
	}
	p.caller.Environment = callerEnv
	p.caller.Key = newKey(t)
	reply, err = p.call(t, "k-2")
	if err != nil || reply.Status != http.StatusUnauthorized {
		t.Fatalf("a listed environment signing with a key the list does not name got %d, %v", reply.Status, err)
	}
	if front.reached.Load() != 0 {
		t.Fatalf("a refused caller reached the front door %d times", front.reached.Load())
	}
}

func fakeCallee(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) *pair {
	t.Helper()
	p := newPair(t, &counting{}, quiet())
	fake := httptest.NewTLSServer(http.HandlerFunc(answer))
	t.Cleanup(fake.Close)
	p.peer.Address = fake.URL
	p.caller.Client = fake.Client()
	return p
}

// @obligation AC-95
func TestReplyMustBeSigned(t *testing.T) {
	unsigned := fakeCallee(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"runId":"run-1"}`))
	})
	if _, err := unsigned.call(t, "k-1"); !errors.Is(err, ErrUnsignedReply) {
		t.Fatalf("an unsigned reply gave %v", err)
	}
	var tampered *pair
	tampered = fakeCallee(t, func(w http.ResponseWriter, r *http.Request) {
		honest := httptest.NewRecorder()
		r.SetPathValue("entry", refundEntry)
		tampered.callee.ServeHTTP(honest, r)
		for name, values := range honest.Header() {
			w.Header()[name] = values
		}
		w.WriteHeader(honest.Code)
		_, _ = w.Write(bytes.ReplaceAll(honest.Body.Bytes(), []byte("run-1"), []byte("run-9")))
	})
	if _, err := tampered.call(t, "k-2"); !errors.Is(err, ErrBadReply) {
		t.Fatalf("a tampered reply gave %v", err)
	}
	var replayed *pair
	replayed = fakeCallee(t, func(w http.ResponseWriter, r *http.Request) {
		sig, _ := readSignature(r.Header)
		sig.Nonce = "an-earlier-call"
		replayed.callee.reply(w, sig, http.StatusAccepted, http.Header{}, []byte(`{"runId":"run-1"}`))
	})
	if _, err := replayed.call(t, "k-3"); !errors.Is(err, ErrBadReply) {
		t.Fatalf("a reply to another call gave %v", err)
	}
}

// @obligation AC-95
func TestReplyMustMatchItsStatusAndKey(t *testing.T) {
	var restatused *pair
	restatused = fakeCallee(t, func(w http.ResponseWriter, r *http.Request) {
		sig, _ := readSignature(r.Header)
		signed, _ := egret.SignRequest(restatused.callee.Signer, egret.Suite(), replyMethod(http.StatusAccepted), sig.Path,
			[]byte(`{}`), clock(), sig.Nonce)
		writeSignature(w.Header(), signed)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	if _, err := restatused.call(t, "k-4"); !errors.Is(err, ErrBadReply) {
		t.Fatalf("a reply whose status was changed gave %v", err)
	}
	wrongKey := fakeCallee(t, func(w http.ResponseWriter, r *http.Request) {
		sig, _ := readSignature(r.Header)
		signed, _ := egret.SignRequest(newKey(t), egret.Suite(), replyMethod(http.StatusOK), sig.Path, []byte(`{}`),
			clock(), sig.Nonce)
		writeSignature(w.Header(), signed)
		_, _ = w.Write([]byte(`{}`))
	})
	if _, err := wrongKey.call(t, "k-5"); !errors.Is(err, ErrBadReply) {
		t.Fatalf("a reply signed by another key gave %v", err)
	}
}

// @obligation AC-96
// @obligation AC-40
func TestRetriedCallStartsNoSecondRun(t *testing.T) {
	g := newGuard(t)
	var logged bytes.Buffer
	p := newPair(t, g.server.FrontDoor(), slog.New(slog.NewJSONHandler(&logged, nil)))
	first, err := p.call(t, "order-A-1")
	if err != nil || first.Status != http.StatusAccepted || first.RunID() == "" || first.Replayed {
		t.Fatalf("the first call gave %d %s, %v", first.Status, first.Body, err)
	}
	again, err := p.call(t, "order-A-1")
	if err != nil || again.RunID() != first.RunID() || !again.Replayed {
		t.Fatalf("the retried call gave %d %s replayed %v, %v", again.Status, again.Body, again.Replayed, err)
	}
	if got := runsOf(t, g.store); got != 1 {
		t.Fatalf("a retried call left %d runs, want 1", got)
	}
	checkAudit(t, logged.String())
}

// checkAudit says the audit record names the caller and the entry and holds no key and no body.
func checkAudit(t *testing.T, logged string) {
	t.Helper()
	if !strings.Contains(logged, `"caller":"`+callerEnv+`"`) || !strings.Contains(logged, `"entry":"`+refundEntry+`"`) ||
		strings.Contains(logged, agentKeyValue) || strings.Contains(logged, "orderId") {
		t.Fatalf("the audit record names the wrong things or holds a secret: %s", logged)
	}
}

// @obligation AC-96
func TestAReplayedSignatureIsRefused(t *testing.T) {
	front := &counting{}
	p := newPair(t, front, quiet())
	p.caller.Nonce = func() string { return "same" }
	if reply, err := p.call(t, "k-1"); err != nil || reply.Status != http.StatusAccepted {
		t.Fatalf("the first call gave %d, %v", reply.Status, err)
	}
	if reply, err := p.call(t, "k-1"); err != nil || reply.Status != http.StatusUnauthorized {
		t.Fatalf("a replayed nonce gave %d, %v", reply.Status, err)
	}
	if front.reached.Load() != 1 {
		t.Fatalf("a replay reached the front door")
	}
}

// @obligation AC-97
func TestCallLandsOnFrontDoor(t *testing.T) {
	g := newGuard(t)
	front := &counting{}
	seen := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		front.last.Store(r.Clone(r.Context()))
		g.server.FrontDoor().ServeHTTP(w, r)
	})
	p := newPair(t, seen, quiet())
	reply, err := p.call(t, "k-1")
	if err != nil || reply.Status != http.StatusAccepted {
		t.Fatalf("the call gave %d %s, %v", reply.Status, reply.Body, err)
	}
	landed := front.last.Load()
	if landed.URL.Path != "/"+refundEntry || landed.Header.Get(door.IdempotencyKey) != "peer:"+callerEnv+":k-1" {
		t.Fatalf("the call landed at %s with key %q", landed.URL.Path, landed.Header.Get(door.IdempotencyKey))
	}
	bearer := door.Bearer(landed.Header.Get("Authorization"))
	verdict := g.door.Identify(door.Call{Bearer: bearer, Now: clock(), Agent: door.AgentCall(landed.Context())})
	if !verdict.Passed() || verdict.CallerKind() != door.CallerAgent {
		t.Fatalf("the front door saw caller kind %q", verdict.CallerKind())
	}
	if (door.Verdict{Actor: events.Actor{Kind: events.ActorKey}}).CallerKind() != events.ActorKey {
		t.Fatalf("a plain key was taken for an agent")
	}
	direct := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/"+refundEntry,
		strings.NewReader(`{}`))
	direct.Header.Set("Content-Type", "application/json")
	answered := httptest.NewRecorder()
	g.server.FrontDoor().ServeHTTP(answered, direct)
	if answered.Code != http.StatusUnauthorized || Pattern != "POST /peers/{entry...}" {
		t.Fatalf("a call between agents found another way in: %d", answered.Code)
	}
}

// @obligation AC-98
func TestSlowCalleeFollowsB25(t *testing.T) {
	front := &counting{}
	p := newPair(t, front, quiet())
	reply, err := p.call(t, "k-1")
	if err != nil || !reply.Accepted() || reply.RunID() != "run-1" || !strings.Contains(string(reply.Body), "follow") {
		t.Fatalf("a slow callee gave %d %s, %v", reply.Status, reply.Body, err)
	}
	if got := front.last.Load().Header.Get("Prefer"); got != "wait=25" {
		t.Fatalf("the front door was asked to wait %q", got)
	}
	if AnswerWithin != 25*time.Second || clientWait > 30*time.Second {
		t.Fatalf("the answer rule is %s and the caller waits %s", AnswerWithin, clientWait)
	}
}

func TestCallRefusalsBeforeSending(t *testing.T) {
	p := newPair(t, &counting{}, quiet())
	ctx := context.Background()
	if _, err := p.caller.Call(ctx, Peer{Environment: calleeEnv, Address: "http://plain.example"}, refundEntry, nil,
		"k"); !errors.Is(err, ErrNotHTTPS) {
		t.Fatalf("plain http gave %v", err)
	}
	if _, err := p.caller.Call(ctx, p.peer, refundEntry, nil, ""); !errors.Is(err, ErrNoKey) {
		t.Fatalf("no idempotency key gave %v", err)
	}
	if _, err := p.caller.Call(ctx, Peer{Environment: "unknown", Address: p.tls.URL}, refundEntry, nil,
		"k"); !errors.Is(err, ErrNoPeer) {
		t.Fatalf("an unknown callee gave %v", err)
	}
	p.tls.Close()
	if _, err := p.call(t, "k"); err == nil {
		t.Fatal("a callee that is down gave no error")
	}
}

func TestInboundRefusals(t *testing.T) {
	front := &counting{}
	p := newPair(t, front, quiet())
	send := func(header http.Header) int {
		request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, Prefix+refundEntry,
			strings.NewReader(`{}`))
		request.SetPathValue("entry", refundEntry)
		request.Header = header
		answered := httptest.NewRecorder()
		p.callee.ServeHTTP(answered, request)
		return answered.Code
	}
	if got := send(http.Header{EnvironmentHeader: {callerEnv}, SignatureHeader: {"not json"}}); got != 401 {
		t.Fatalf("an unreadable signature gave %d", got)
	}
	sig, _ := egret.SignRequest(p.caller.Key, egret.Suite(), http.MethodPost, target(calleeEnv, refundEntry),
		[]byte(`{}`), clock(), "n")
	header := http.Header{EnvironmentHeader: {callerEnv}}
	writeSignature(header, sig)
	if got := send(header); got != http.StatusBadRequest {
		t.Fatalf("no idempotency key gave %d", got)
	}
	broken := httptest.NewRequestWithContext(context.Background(), http.MethodPost, Prefix+refundEntry, failing{})
	answered := httptest.NewRecorder()
	p.callee.ServeHTTP(answered, broken)
	if answered.Code != http.StatusBadRequest || front.reached.Load() != 0 {
		t.Fatalf("an unreadable body gave %d", answered.Code)
	}
	if _, err := NewInbound(Inbound{}); err == nil {
		t.Fatal("an empty inbound route was built")
	}
	built, err := NewInbound(Inbound{
		Environment: calleeEnv, Signer: p.callee.Signer, AgentKey: "a", List: p.list, Front: front,
	})
	if err != nil || built.Clock == nil || built.Nonces == nil || built.Logger == nil {
		t.Fatalf("the defaults were not filled: %v", err)
	}
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, errors.New("the body broke") }

func TestRecorderKeepsTheFirstStatus(t *testing.T) {
	r := &recorder{header: http.Header{}, status: http.StatusOK}
	_, _ = r.Write([]byte("x"))
	r.WriteHeader(http.StatusTeapot)
	if r.status != http.StatusOK || r.body.String() != "x" {
		t.Fatalf("the recorder kept %d %q", r.status, r.body.String())
	}
}

// @obligation AC-97
// TestTheAgentKeyPassesOnlyThroughThePeersRoute proves the agent- prefix is reserved: the agent key presented straight
// at the front door, from outside the peers route, is refused, and a plain key is refused on a call the peers route
// marked, so only a verified call between agents reads as the agent caller kind.
func TestTheAgentKeyPassesOnlyThroughThePeersRoute(t *testing.T) {
	g := newGuard(t)
	direct := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/"+refundEntry,
		strings.NewReader(`{}`))
	direct.Header.Set("Content-Type", "application/json")
	direct.Header.Set("Authorization", "Bearer "+agentKeyValue)
	direct.Header.Set(door.IdempotencyKey, "outside-1")
	answered := httptest.NewRecorder()
	g.server.FrontDoor().ServeHTTP(answered, direct)
	if answered.Code != http.StatusUnauthorized {
		t.Fatalf("the agent key passed the front door from outside the peers route: %d", answered.Code)
	}
	if g.door.Identify(door.Call{Bearer: agentKeyValue, Now: clock()}).Passed() {
		t.Fatalf("the door took the agent key on an unmarked call")
	}
	if !door.AgentCall(door.WithAgentCall(context.Background())) || door.AgentCall(context.Background()) {
		t.Fatalf("the in-process mark does not read back")
	}
}
