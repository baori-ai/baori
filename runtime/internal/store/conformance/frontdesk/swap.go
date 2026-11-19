package frontdesk

import (
	"context"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

func swap(t suite.T, d frontdesk.Desk, k frontdesk.Key, was frontdesk.Item, next *frontdesk.Item) bool {
	t.Helper()
	changed, err := d.Swap(context.Background(), k, frontdesk.Match{Value: was.Value, ExpiresAt: was.ExpiresAt}, next)
	check(t, err == nil, "swapping %v: %v", k, err)
	return changed
}

// swapped interleaves a claim that expires, a second claim of the same key and a late swap or delete of the first:
// the late one changes nothing, the one that matches changes the item, and of many racing swaps exactly one wins.
func swapped(t suite.T, h Harness) {
	d, c := open(t, h)
	k := key("t1", frontdesk.WakeClaim, "claim-1")
	first := item(k, `{"digest":"d"}`, noon().Add(time.Minute))
	put(t, d, frontdesk.Put{Item: first, OnlyIfAbsent: true})
	c.set(noon().Add(time.Minute))
	check(t, !swap(t, d, k, first, nil), "a delete of an expired item answered changed")
	second := item(k, `{"digest":"d"}`, noon().Add(2*time.Minute))
	put(t, d, frontdesk.Put{Item: second, OnlyIfAbsent: true})
	settled := item(k, `{"digest":"d","runId":"r1"}`, noon().Add(time.Hour))
	check(t, !swap(t, d, k, first, &settled), "a late swap of the first claim overwrote the second")
	check(t, !swap(t, d, k, first, nil), "a late delete of the first claim removed the second")
	other := item(k, `{"digest":"e"}`, second.ExpiresAt)
	check(t, !swap(t, d, k, other, nil), "a delete expecting another value removed the item")
	held, found := get(t, d, k)
	check(t, found && string(held.Value) == string(second.Value) && held.ExpiresAt.Equal(second.ExpiresAt),
		"the second claim reads %v %s until %v", found, held.Value, held.ExpiresAt)
	wins := race(Writers, func(i int) bool {
		next := item(k, fmt.Sprintf(`{"digest":"d","runId":"r%d"}`, i), noon().Add(time.Hour))
		changed, err := d.Swap(context.Background(), k, frontdesk.Match{
			Value:     second.Value,
			ExpiresAt: second.ExpiresAt,
		}, &next)
		return changed && err == nil
	})
	won := 0
	for _, w := range wins {
		if w {
			won++
		}
	}
	check(t, won == 1, "%d racing swaps changed the item, want exactly one", won)
	held, _ = get(t, d, k)
	check(t, swap(t, d, k, held, nil), "a delete of the item it expects answered unchanged")
	_, found = get(t, d, k)
	check(t, !found, "a matched delete left the item")
}
