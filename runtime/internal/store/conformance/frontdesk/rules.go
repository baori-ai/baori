package frontdesk

import (
	"context"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

func tenants(t suite.T, h Harness) {
	d, _ := open(t, h)
	ends := noon().Add(time.Hour)
	for _, kind := range []frontdesk.Kind{frontdesk.WebhookDedup, frontdesk.StatusCard} {
		mine, theirs := key("t1", kind, "same"), key("t2", kind, "same")
		put(t, d, frontdesk.Put{Item: item(mine, `"t1"`, ends), OnlyIfAbsent: true})
		_, found := get(t, d, theirs)
		check(t, !found, "tenant t2 reads the %s of t1", kind)
		got := put(t, d, frontdesk.Put{Item: item(theirs, `"t2"`, ends), OnlyIfAbsent: true})
		check(t, got == frontdesk.Written, "tenant t2 could not claim its own %s: %s", kind, got)
		read, _ := get(t, d, mine)
		check(t, string(read.Value) == `"t1"`, "the %s of t1 reads %s", kind, read.Value)
	}
	bucket := func(tenant string) int64 {
		count, err := d.Increment(context.Background(), key(tenant, frontdesk.RateLimit, "same"), 1, ends)
		check(t, err == nil, "counting for %s: %v", tenant, err)
		return count
	}
	bucket("t1")
	check(t, bucket("t2") == 1, "tenant t2 counts in the bucket of t1")
}

// lastSlot has a burst of callers take a window with one slot left: exactly one passes.
func lastSlot(t suite.T, h Harness) {
	d, _ := open(t, h)
	const allowance = 10
	k := key("t1", frontdesk.RateLimit, "burst")
	ends := noon().Add(time.Minute)
	_, err := d.Increment(context.Background(), k, allowance-1, ends)
	check(t, err == nil, "filling the window: %v", err)
	passed := 0
	for _, count := range race(Writers, func(int) int64 {
		count, _ := d.Increment(context.Background(), k, 1, ends)
		return count
	}) {
		if count == allowance {
			passed++
		}
	}
	check(t, passed == 1, "%d callers took the last slot, want exactly one", passed)
}

func refused(t suite.T, h Harness) {
	d, _ := open(t, h)
	ends := noon().Add(time.Hour)
	for _, kind := range []frontdesk.Kind{"memory", "knowledge", ""} {
		k := key("t1", kind, "x")
		_, err := d.Put(context.Background(), frontdesk.Put{Item: item(k, `1`, ends)})
		_, _, got := d.Get(context.Background(), k)
		_, counted := d.Increment(context.Background(), k, 1, ends)
		gone := d.Delete(context.Background(), k)
		check(t, refusedAll(err, got, counted, gone), "the kind %q gave %v %v %v %v, want each refused", kind, err, got,
			counted, gone)
	}
	k := key("t1", frontdesk.ShortAnswer, "x")
	_, err := d.Put(context.Background(), frontdesk.Put{Item: item(k, `1`, time.Time{})})
	_, counted := d.Increment(context.Background(), k, 1, time.Time{})
	unnamed := key("t1", frontdesk.ShortAnswer, "")
	_, _, nameless := d.Get(context.Background(), unnamed)
	check(t, refusedAll(err, counted, nameless), "an item with no expiry or no name gave %v %v %v", err, counted, nameless)
	_, found := get(t, d, k)
	check(t, !found, "an item with no expiry was stored")
}

// emptyTenant has every call name a key with no tenant: each is refused, and nothing is kept under the empty tenant.
func emptyTenant(t suite.T, h Harness) {
	d, _ := open(t, h)
	ends := noon().Add(time.Hour)
	k := key("", frontdesk.StatusCard, "run-1")
	ctx := context.Background()
	_, put := d.Put(ctx, frontdesk.Put{Item: item(k, `1`, ends), OnlyIfAbsent: true})
	_, _, got := d.Get(ctx, k)
	_, counted := d.Increment(ctx, k, 1, ends)
	gone := d.Delete(ctx, k)
	_, swapped := d.Swap(ctx, k, frontdesk.Match{Value: []byte(`1`), ExpiresAt: ends}, nil)
	_, replaced := d.Swap(ctx, k, frontdesk.Match{Value: []byte(`1`), ExpiresAt: ends}, &frontdesk.Item{
		Value: []byte(`2`), ExpiresAt: ends,
	})
	check(t, refusedAll(put, got, counted, gone, swapped, replaced),
		"an empty tenant gave %v %v %v %v %v %v, want each refused", put, got, counted, gone, swapped, replaced)
}

func refusedAll(errs ...error) bool {
	for _, err := range errs {
		if !errors.Is(err, frontdesk.ErrRefused) {
			return false
		}
	}
	return true
}

func replacedAndDeleted(t suite.T, h Harness) {
	d, _ := open(t, h)
	k := key("t1", frontdesk.ApprovalCopy, "approval-1")
	put(t, d, frontdesk.Put{Item: item(k, `{"v":1}`, noon().Add(time.Hour))})
	got := put(t, d, frontdesk.Put{Item: item(k, `{"v":2}`, noon().Add(2*time.Hour))})
	read, _ := get(t, d, k)
	check(t, got == frontdesk.Written && string(read.Value) == `{"v":2}`, "a put over a live item gave %s and %s",
		got, read.Value)
	check(t, read.ExpiresAt.Equal(noon().Add(2*time.Hour)), "the replaced item expires at %v", read.ExpiresAt)
	again := put(t, d, frontdesk.Put{Item: item(k, `{"v":3}`, noon().Add(time.Hour)), OnlyIfAbsent: true})
	check(t, again == frontdesk.Exists, "an only-if-absent put over a live item answered %s", again)
	check(t, d.Delete(context.Background(), k) == nil, "deleting failed")
	_, found := get(t, d, k)
	check(t, !found, "a deleted item is still read")
	check(t, d.Delete(context.Background(), k) == nil, "deleting a missing item failed")
}
