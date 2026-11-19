package frontdesk_test

import (
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

// takeover is a desk on which, just after the first guard reads its pending claim, the claim's lease runs out and a
// second guard claims the key: the race a read-then-write settle or forget loses.
type takeover struct {
	frontdesk.Desk
	then func()
}

func (d *takeover) Get(ctx context.Context, key frontdesk.Key) (frontdesk.Item, bool, error) {
	item, found, err := d.Desk.Get(ctx, key)
	if then := d.then; then != nil {
		d.then = nil
		then()
	}
	return item, found, err
}

// AC-11: a late settle or forget of a claim another guard took over after its lease ran out changes nothing, so the
// same key never starts two runs.
func TestAC11ALateSettleOrForgetNeverTouchesAClaimAnotherGuardTookOver(t *testing.T) {
	for _, late := range []string{"settle", "forget"} {
		lateAfterTakeover(t, late)
	}
}

// lateAfterTakeover claims a key, lets another guard take it over once the lease ran out, then settles or forgets
// the first claim late, and checks the takeover claim stands.
func lateAfterTakeover(t *testing.T, late string) {
	t.Helper()
	c := &clock{at: time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)}
	inside := frontdesk.NewInside(c.now)
	racing := &takeover{Desk: inside}
	a, b := onDesk(racing), onDesk(inside)
	lease, taken := c.at.Add(time.Minute), c.at.Add(2*time.Minute)
	if _, claimed, err := a.ClaimRepeat(repeatOf("webhook:orders", lease), c.at); !claimed || err != nil {
		t.Fatalf("%s: the first claim gave %v %v", late, claimed, err)
	}
	racing.then = func() {
		c.at = lease
		if _, claimed, err := b.ClaimRepeat(repeatOf("webhook:orders", taken), c.at); !claimed || err != nil {
			t.Fatalf("%s: the takeover claim gave %v %v", late, claimed, err)
		}
	}
	actLate(t, a, late, lease, c.at)
	held, found, _ := b.Repeat("webhook:orders", "delivery-1", c.at)
	if !found || held.RunID != "" || !held.Expires.Equal(taken) {
		t.Fatalf("%s: the takeover claim reads %+v %v", late, held, found)
	}
	if _, claimed, _ := b.ClaimRepeat(repeatOf("webhook:orders", taken), c.at); claimed {
		t.Fatalf("%s: a third delivery claimed the key again", late)
	}
}

// actLate settles or forgets the first claim by its lease, after the takeover; neither may touch the key.
func actLate(t *testing.T, a store.Store, late string, lease, now time.Time) {
	t.Helper()
	if late != "settle" {
		if err := a.ForgetRepeat("webhook:orders", "delivery-1", lease); err != nil {
			t.Fatal(err)
		}
		return
	}
	settled := repeatOf("webhook:orders", now.Add(time.Hour))
	settled.RunID = started
	if kept, err := a.SettleRepeat(settled, lease); kept || err != nil {
		t.Fatalf("a late settle gave %v %v, want refused", kept, err)
	}
}
