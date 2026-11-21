package egret

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/wakes"
)

func noSpread() func() float64 {
	return func() float64 { return 0 }
}

// recordingTransport records the idempotency key and body of every outbound call, fails the call at failAt, and answers
// each call with the matching reply, so a test drives the connector's keying, body and outcome without a real server.
type recordingTransport struct {
	keys        []string
	bodies      [][]byte
	replies     []string
	statuses    []int
	retryAfters []int
	failAt      int
	n           int
}

func (rt *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.keys = append(rt.keys, req.Header.Get(headerIdempotency))
	data, _ := io.ReadAll(req.Body)
	rt.bodies = append(rt.bodies, data)
	rt.n++
	if rt.n == rt.failAt {
		return nil, errors.New("the call was dropped")
	}
	idx := rt.n - 1
	reply := `{"contract_version":"1"}`
	if idx < len(rt.replies) {
		reply = rt.replies[idx]
	}
	status := http.StatusOK
	if idx < len(rt.statuses) && rt.statuses[idx] != 0 {
		status = rt.statuses[idx]
	}
	header := make(http.Header)
	if idx < len(rt.retryAfters) && rt.retryAfters[idx] > 0 {
		header.Set("Retry-After", strconv.Itoa(rt.retryAfters[idx]))
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(reply)), Header: header}, nil
}

func recordingConnector(t *testing.T, rt *recordingTransport) *Connector {
	t.Helper()
	client, err := NewClient("https://egret.example", newKey(t), fixedClock{now: time.Unix(1000, 0)},
		&http.Client{Transport: rt}, nonceSource())
	if err != nil {
		t.Fatalf("building the client: %v", err)
	}
	return NewConnector(client, &MemoryStore{}, fixedClock{now: time.Unix(1000, 0)}, wakes.Inside{}, noSpread())
}

func okReport() ObservedState {
	return ObservedState{Environment: "p", Release: "r1", Health: HealthOK, At: 1}
}

// @obligation AC-15
// AC-15: the idempotency key is stable across retries of one logical sync and distinct across new syncs, and is not
// derived from the time of sending, so one update is counted once.
func TestAc15IdempotencyKeyStableOnRetryDistinctOnNewSync(t *testing.T) {
	rt := &recordingTransport{failAt: 1}
	conn := recordingConnector(t, rt)
	_, _, _ = conn.Sync(context.Background(), okReport())
	if _, _, err := conn.Sync(context.Background(), okReport()); err != nil {
		t.Fatalf("the retry failed: %v", err)
	}
	if _, _, err := conn.Sync(context.Background(), okReport()); err != nil {
		t.Fatalf("the new sync failed: %v", err)
	}
	if rt.keys[0] != rt.keys[1] {
		t.Fatalf("the retry carried a different key: %q then %q", rt.keys[0], rt.keys[1])
	}
	if rt.keys[2] == rt.keys[0] {
		t.Fatalf("a new sync reused the key of the last one: %q", rt.keys[2])
	}
}

// @obligation AC-17
// AC-17: every sync body carries the last applied desired-state and permission-snapshot sequence numbers and hashes, so
// a restored Egret notices a document it never issued.
func TestAc17SyncBodyCarriesSeqAndHashes(t *testing.T) {
	rt := &recordingTransport{}
	conn := recordingConnector(t, rt)
	conn.SetReport(SyncReport{DesiredSeq: 5, DesiredHash: "dh", SnapshotSeq: 9, SnapshotHash: "sh"})
	if _, _, err := conn.Sync(context.Background(), okReport()); err != nil {
		t.Fatalf("sync failed: %v", err)
	}
	var body SyncBody
	if err := json.Unmarshal(rt.bodies[0], &body); err != nil {
		t.Fatalf("the sync body did not decode: %v", err)
	}
	if body.Report.DesiredSeq != 5 || body.Report.DesiredHash != "dh" || body.Report.SnapshotSeq != 9 {
		t.Fatalf("the sync body did not carry the numbers and hashes: %+v", body.Report)
	}
}

// @obligation AC-16
// AC-16: Egret delivers the reconcile ask inside the sync reply over the outbound-only link, and the connector answers
// with the signed documents it holds on its next outbound sync, opening no inbound connection.
func TestAc16ReconcileAskRidesTheReply(t *testing.T) {
	rt := &recordingTransport{replies: []string{`{"reconcile":true,"contract_version":"1"}`, `{"contract_version":"1"}`}}
	conn := recordingConnector(t, rt)
	conn.SetHeld(Held{DesiredToken: tokenDesired, SnapshotToken: tokenSnapshot})
	if _, _, err := conn.Sync(context.Background(), okReport()); err != nil {
		t.Fatalf("the first sync failed: %v", err)
	}
	if _, _, err := conn.Sync(context.Background(), okReport()); err != nil {
		t.Fatalf("the second sync failed: %v", err)
	}
	var first, second SyncBody
	_ = json.Unmarshal(rt.bodies[0], &first)
	_ = json.Unmarshal(rt.bodies[1], &second)
	if first.Supplied != nil {
		t.Fatalf("the connector supplied documents before Egret asked")
	}
	if second.Supplied == nil || second.Supplied.Desired != tokenDesired {
		t.Fatalf("the connector did not answer the reconcile ask on its next sync: %+v", second.Supplied)
	}
}

// @obligation AC-25
// AC-25: a dropped sync or document is detected and caught up as an outcome distinct from a failed-call backoff.
func TestAc25DropIsCaughtUpDistinctFromBackoff(t *testing.T) {
	failing := &recordingTransport{failAt: 1}
	conn := recordingConnector(t, failing)
	if _, _, err := conn.Sync(context.Background(), okReport()); err == nil {
		t.Fatalf("a dropped call did not fail")
	}
	if conn.Outcome() != OutcomeBackoff {
		t.Fatalf("a failed call was not a backoff: %v", conn.Outcome())
	}
	dropped := &recordingTransport{replies: []string{`{"dropped":true,"contract_version":"1"}`}}
	caughtUp := recordingConnector(t, dropped)
	if _, _, err := caughtUp.Sync(context.Background(), okReport()); err != nil {
		t.Fatalf("the catch-up sync failed: %v", err)
	}
	if caughtUp.Outcome() != OutcomeCaughtUp {
		t.Fatalf("a dropped document was not caught up: %v", caughtUp.Outcome())
	}
}

// @obligation AC-19
// AC-19: the plus or minus ten percent spread is applied before the max with Retry-After, so even at the lowest jitter
// the next call is never scheduled before the Retry-After Egret named.
func TestAc19RetryAfterIsAFloorBelowTheJitter(t *testing.T) {
	conn := NewConnector(nil, &MemoryStore{}, fixedClock{}, wakes.Inside{}, func() float64 { return 0 })
	wait := conn.Backoff(Reply{RetryAfter: 600}, time.Unix(1000, 0))
	if wait < 600*time.Second {
		t.Fatalf("the spread fell below the Retry-After floor: %v", wait)
	}
}

// @obligation AC-8
// @obligation AC-15
// @obligation AC-19
// AC-8/AC-15/AC-19: on the live Sync path a server error carrying a Retry-After is a not-delivered attempt: the wait
// honours Retry-After through the spread-before-floor path, the idempotency key is reused on the retry, and the sync is
// reported neither delivered nor healthy.
func TestAc8SyncTreatsRetryAfterAsNotDelivered(t *testing.T) {
	rt := &recordingTransport{statuses: []int{503}, retryAfters: []int{600, 0}}
	conn := recordingConnector(t, rt)
	_, wait, err := conn.Sync(context.Background(), okReport())
	if !errors.Is(err, ErrBackoff) {
		t.Fatalf("a 5xx Retry-After reply was treated as delivered: %v", err)
	}
	if wait < 600*time.Second {
		t.Fatalf("the live Sync did not honour the Retry-After floor: %v", wait)
	}
	if conn.Outcome() == OutcomeDelivered {
		t.Fatalf("a not-delivered sync reported delivered")
	}
	if conn.Health().Code == HealthOK {
		t.Fatalf("a not-delivered sync reported healthy")
	}
	if _, _, err := conn.Sync(context.Background(), okReport()); err != nil {
		t.Fatalf("the retry failed: %v", err)
	}
	if rt.keys[0] != rt.keys[1] {
		t.Fatalf("the retry used a different idempotency key: %q then %q", rt.keys[0], rt.keys[1])
	}
}

// @obligation AC-8
// AC-8: the next interval comes from the reply, with a random spread around it.
func TestAc8IntervalComesFromTheReply(t *testing.T) {
	conn := NewConnector(nil, &MemoryStore{}, fixedClock{}, wakes.Inside{}, noSpread())
	now := time.Unix(1000, 0)
	wait := conn.Next(Reply{IntervalSeconds: 120}, now)
	if wait != 120*time.Second {
		t.Fatalf("the interval did not come from the reply: %v", wait)
	}
	if conn.Next(Reply{}, now) != defaultInterval {
		t.Fatalf("a reply with no interval did not fall back to the default")
	}
}

// @obligation AC-8
// AC-8: a fast window gives a fast interval while someone waits and expires after five minutes.
func TestAc8FastWindowExpiresAfterFiveMinutes(t *testing.T) {
	conn := NewConnector(nil, &MemoryStore{}, fixedClock{}, wakes.Inside{}, noSpread())
	start := time.Unix(1000, 0)
	conn.BeginFast(start)
	if conn.Next(Reply{IntervalSeconds: 120}, start.Add(time.Minute)) != fastInterval {
		t.Fatalf("the fast window did not give the fast interval")
	}
	if conn.Next(Reply{IntervalSeconds: 120}, start.Add(6*time.Minute)) != 120*time.Second {
		t.Fatalf("the fast window did not expire after five minutes")
	}
}

// @obligation AC-8
// AC-8: backoff doubles each failure within the ceiling and honours a Retry-After floor (EC-3).
func TestAc8BackoffHonoursRetryAfter(t *testing.T) {
	conn := NewConnector(nil, &MemoryStore{}, fixedClock{}, wakes.Inside{}, noSpread())
	now := time.Unix(1000, 0)
	first := conn.Backoff(Reply{}, now)
	second := conn.Backoff(Reply{}, now)
	if second <= first {
		t.Fatalf("backoff did not grow: %v then %v", first, second)
	}
	honoured := conn.Backoff(Reply{RetryAfter: 600}, now)
	if honoured != 600*time.Second {
		t.Fatalf("backoff did not honour Retry-After: %v", honoured)
	}
}

// @obligation AC-9
// AC-9: the connector runs on the server path with wakes.Inside and reads time through the engine clock seam.
func TestAc9ServerPathUsesInsideAndTheClockSeam(t *testing.T) {
	clock := fixedClock{now: time.Unix(1000, 0)}
	conn := NewConnector(nil, &MemoryStore{}, clock, wakes.Inside{}, noSpread())
	if err := conn.wakes.Once(context.Background(), wakes.Wake{}); err != nil {
		t.Fatalf("the server-path wake scheduler armed something: %v", err)
	}
	if conn.Health().Code != HealthUnknown {
		t.Fatalf("with no sync the health was not unknown")
	}
	conn.lastSeen = clock.now
	if conn.Health().Code != HealthOK {
		t.Fatalf("the health did not read the clock seam: %+v", conn.Health())
	}
}

// @obligation AC-9
// AC-9: a run through Sync reports observed state, reads the reply and records the last-seen time.
func TestAc9SyncReportsAndRecordsLastSeen(t *testing.T) {
	key := newKey(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"interval_seconds":45,"contract_version":"1"}`))
	}))
	defer server.Close()
	clock := fixedClock{now: time.Unix(5000, 0)}
	client, err := NewClient(server.URL, key, clock, server.Client(), nonceSource())
	if err != nil {
		t.Fatalf("building the client: %v", err)
	}
	conn := NewConnector(client, &MemoryStore{}, clock, wakes.Inside{}, noSpread())
	report := ObservedState{Environment: envProduction, Release: "r1", Health: HealthOK, At: 5000}
	reply, wait, err := conn.Sync(context.Background(), report)
	if err != nil || reply.IntervalSeconds != 45 || wait != 45*time.Second {
		t.Fatalf("sync did not read the reply: %+v %v %v", reply, wait, err)
	}
	if conn.lastSeen != clock.now {
		t.Fatalf("sync did not record the last-seen time")
	}
}

func TestSyncBacksOffAFailedCall(t *testing.T) {
	key := newKey(t)
	dead := &http.Client{Timeout: time.Millisecond}
	client, _ := NewClient("https://127.0.0.1:1", key, fixedClock{}, dead, nonceSource())
	conn := NewConnector(client, &MemoryStore{}, fixedClock{}, wakes.Inside{}, noSpread())
	report := ObservedState{Environment: "p", At: 1}
	_, wait, err := conn.Sync(context.Background(), report)
	if err == nil || wait < minBackoff {
		t.Fatalf("a failed sync did not back off: %v %v", wait, err)
	}
}

func TestSyncRefusesAnInvalidReport(t *testing.T) {
	conn := NewConnector(nil, &MemoryStore{}, fixedClock{}, wakes.Inside{}, noSpread())
	report := ObservedState{Environment: "p", Failure: "has spaces here", At: 1}
	if _, _, err := conn.Sync(context.Background(), report); err == nil {
		t.Fatalf("an invalid report was sent")
	}
}
