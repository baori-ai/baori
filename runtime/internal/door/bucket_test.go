package door_test

import (
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/keys"
)

func burstRoute() entries.Route {
	route := refundRoute()
	route.RateLimit = &entries.RateLimit{Count: 6, Per: perMinute, Burst: 10}
	return route
}

func TestAC15ABurstPassesTheNextWaitsForItsTokenAndOthersAreUnaffected(t *testing.T) {
	d := newDoor(t, false)
	at := moment()
	for i := 1; i <= 10; i++ {
		if got := d.Admit(burstRoute(), door.Call{Bearer: deskKey, Now: at}); !got.Passed() {
			t.Fatalf("call %d of the burst: %+v", i, got)
		}
	}
	over := d.Admit(burstRoute(), door.Call{Bearer: deskKey, Now: at})
	want := "Too many calls with this key. Try again in 10 seconds."
	if over.Status != http.StatusTooManyRequests || over.Sentence != want || over.RetryAfter != 10*time.Second {
		t.Fatalf("got %+v, want 429 with %q", over, want)
	}
	if got := d.Admit(burstRoute(), door.Call{Bearer: keys.DevKey, Loopback: true, Now: at}); !got.Passed() {
		t.Errorf("a second caller was limited: %+v", got)
	}
	other := burstRoute()
	other.Address = "/support/other"
	if got := d.Admit(other, door.Call{Bearer: deskKey, Now: at}); !got.Passed() {
		t.Errorf("a second route was limited: %+v", got)
	}
	if got := d.Admit(burstRoute(), door.Call{Bearer: deskKey, Now: at.Add(10 * time.Second)}); !got.Passed() {
		t.Errorf("one more did not pass after the refill interval: %+v", got)
	}
	if got := d.Admit(burstRoute(), door.Call{Bearer: deskKey, Now: at.Add(10 * time.Second)}); got.Passed() {
		t.Error("a second one passed on one refilled token")
	}
}

func TestAC25ALimitWithNoBurstAdmitsUpToTheCountAsBefore(t *testing.T) {
	limiter := door.NewLimiter()
	route := refundRoute()
	route.RateLimit = &entries.RateLimit{Count: 3, Per: "hour"}
	for i := 1; i <= 3; i++ {
		if ok, _ := limiter.Allow("k", route, moment()); !ok {
			t.Fatalf("call %d was limited", i)
		}
	}
	if ok, wait := limiter.Allow("k", route, moment()); ok || wait != 20*time.Minute {
		t.Errorf("got %v, %v, want a wait of 20 minutes", ok, wait)
	}
}

func TestAC15ABucketUnderParallelLoadAdmitsExactlyItsBurst(t *testing.T) {
	d := newDoor(t, false)
	var admitted atomic.Int64
	var group sync.WaitGroup
	for range 300 {
		group.Go(func() {
			if d.Admit(burstRoute(), door.Call{Bearer: deskKey, Now: moment()}).Passed() {
				admitted.Add(1)
			}
		})
	}
	group.Wait()
	if admitted.Load() != 10 {
		t.Errorf("admitted %d, want the burst of 10", admitted.Load())
	}
}

func TestFR14CheckSpendsNoTokenAndAllowSpendsOne(t *testing.T) {
	limiter := door.NewLimiter()
	route := refundRoute()
	route.RateLimit = &entries.RateLimit{Count: 1, Per: perMinute}
	for range 5 {
		if ok, _ := limiter.Check("webhook:zendesk", route, moment()); !ok {
			t.Fatal("a check spent a token")
		}
	}
	limiter.Allow("webhook:zendesk", route, moment())
	if ok, wait := limiter.Check("webhook:zendesk", route, moment()); ok || wait != time.Minute {
		t.Errorf("got %v, %v after the one token was spent", ok, wait)
	}
}

func TestAC17TheLimiterStaysAtItsCapUnderAFloodOfCallers(t *testing.T) {
	limiter := door.NewLimiterOf(50)
	for i := range 1000 {
		limiter.Allow(fmt.Sprintf("key:%d", i), refundRoute(), moment())
	}
	if limiter.Open() != 50 {
		t.Errorf("holds %d buckets, want the cap of 50", limiter.Open())
	}
}
