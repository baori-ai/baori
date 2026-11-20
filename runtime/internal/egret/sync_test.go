package egret

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/wakes"
)

func noSpread() func() float64 {
	return func() float64 { return 0.5 }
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
		_, _ = w.Write([]byte(`{"interval_seconds":45}`))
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
