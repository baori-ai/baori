package door_test

import (
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/keys"
)

func TestAC24TheSixtyFirstCallWaitsForTheNextTokenAndThenPasses(t *testing.T) {
	d := newDoor(t, false)
	start := moment().Add(10 * time.Second)
	for i := 1; i <= 60; i++ {
		if got := d.Admit(refundRoute(), door.Call{Bearer: deskKey, Now: start}); !got.Passed() {
			t.Fatalf("call %d: got %+v", i, got)
		}
	}
	over := d.Admit(refundRoute(), door.Call{Bearer: deskKey, Now: start})
	if over.Status != http.StatusTooManyRequests || over.RetrySeconds() != 1 {
		t.Errorf("got %+v, want 429 retrying in 1 second", over)
	}
	if got := d.Admit(refundRoute(), door.Call{Bearer: keys.DevKey, Loopback: true, Now: start}); !got.Passed() {
		t.Errorf("another caller was limited: %+v", got)
	}
	other := refundRoute()
	other.Address = "/support/other"
	if got := d.Admit(other, door.Call{Bearer: deskKey, Now: start}); !got.Passed() {
		t.Errorf("another route was limited: %+v", got)
	}
	if got := d.Admit(refundRoute(), door.Call{Bearer: deskKey, Now: start.Add(time.Second)}); !got.Passed() {
		t.Errorf("the next token was limited: %+v", got)
	}
}

func TestFR49AKeylessCallUsesNoBucketAndFullBucketsAreDropped(t *testing.T) {
	d := newDoor(t, false)
	for range 100 {
		d.Admit(refundRoute(), door.Call{Bearer: "wrong", Now: moment()})
	}
	if d.Limiter.Open() != 0 {
		t.Errorf("a refused key opened %d buckets", d.Limiter.Open())
	}
	d.Admit(refundRoute(), door.Call{Bearer: deskKey, Now: moment()})
	d.Admit(refundRoute(), door.Call{Bearer: deskKey, Now: moment().Add(time.Hour)})
	if d.Limiter.Open() != 1 {
		t.Errorf("got %d buckets, want the full one dropped", d.Limiter.Open())
	}
	if ok, _ := d.Limiter.Allow("x", openRoute(), moment()); !ok {
		t.Error("a route with no limit was limited")
	}
}

func TestAC25AParallelBurstAdmitsExactlyTheLimit(t *testing.T) {
	d := newDoor(t, false)
	var admitted atomic.Int64
	var group sync.WaitGroup
	for range 200 {
		group.Go(func() {
			if d.Admit(refundRoute(), door.Call{Bearer: deskKey, Now: moment()}).Passed() {
				admitted.Add(1)
			}
		})
	}
	group.Wait()
	if admitted.Load() != 60 {
		t.Errorf("admitted %d, want 60", admitted.Load())
	}
}

func TestEveryWindowLengthRollsOnItsOwnBoundary(t *testing.T) {
	cases := map[string]time.Duration{"sec": time.Second, perMinute: time.Minute, "hour": time.Hour, "day": 24 * time.Hour}
	for per, span := range cases {
		limiter := door.NewLimiter()
		route := refundRoute()
		route.RateLimit.Per = per
		route.RateLimit.Count = 1
		at := moment().Truncate(span)
		if ok, _ := limiter.Allow("k", route, at); !ok {
			t.Errorf("%s: the first call was limited", per)
		}
		if ok, wait := limiter.Allow("k", route, at); ok || wait != span {
			t.Errorf("%s: got %v, %v, want a wait of %v", per, ok, wait, span)
		}
	}
}

func TestABrokenKeysFileRefusesEveryNamedKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &door.Door{Keys: keys.NewStore(path), Limiter: door.NewLimiter()}
	if got := d.Admit(refundRoute(), door.Call{Bearer: deskKey, Now: moment()}); got.Status != http.StatusUnauthorized {
		t.Errorf("got %+v, want 401", got)
	}
	if (door.Verdict{RetryAfter: 0}).RetrySeconds() != 1 {
		t.Error("a retry is at least one second")
	}
	if door.GroupOf(openRoute()) != "" {
		t.Error("an open route has a group")
	}
}
