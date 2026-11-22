// Package frontdesk is the one conformance suite of the front desk. The in-process desk, the embedded file and
// Postgres each run it, and a later backend (the DynamoDB desk of Phase E) is wired by passing it, never a parallel
// suite, so every backend gives the same answers for the same calls.
package frontdesk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// Harness makes the desk under test, reading the time from the clock the suite gives it.
type Harness struct {
	Fresh func(t *testing.T, now func() time.Time) frontdesk.Desk
}

// Writers is how many callers each race check runs at once.
const Writers = 16

// Run runs every check of the front desk.
func Run(t *testing.T, h Harness) {
	t.Helper()
	On(suite.Of(t), h)
}

// On runs every check on a real test or a recorder.
func On(t suite.T, h Harness) {
	t.Helper()
	t.Run("AC-3 an item is read only before its expiry", func(t suite.T) { expiry(t, h) })
	t.Run("AC-5 a value over 64 KiB is refused before the write", func(t suite.T) { tooLarge(t, h) })
	t.Run("AC-8 one of many only-if-absent writers is written", func(t suite.T) { onlyOne(t, h) })
	t.Run("AC-8 parallel increments count exactly", func(t suite.T) { counted(t, h) })
	t.Run("AC-8 an expired item is replaced in place", func(t suite.T) { replaced(t, h) })
	t.Run("AC-9 one tenant never reads or claims another's item", func(t suite.T) { tenants(t, h) })
	t.Run("AC-15 exactly one caller takes the last slot of a window", func(t suite.T) { lastSlot(t, h) })
	t.Run("AC-7 a kind off the list or an item with no expiry is refused", func(t suite.T) { refused(t, h) })
	t.Run("AC-12 empty_tenant_is_refused before any call", func(t suite.T) { emptyTenant(t, h) })
	t.Run("AC-7 a put replaces and a delete removes", func(t suite.T) { replacedAndDeleted(t, h) })
	t.Run("AC-8 a compare-and-set changes only the item it expects", func(t suite.T) { swapped(t, h) })
}

// clock is the suite's injected time.
type clock struct{ at atomic.Int64 }

func (c *clock) now() time.Time   { return time.Unix(0, c.at.Load()).UTC() }
func (c *clock) set(at time.Time) { c.at.Store(at.UnixNano()) }

func noon() time.Time {
	return time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
}

func open(t suite.T, h Harness) (frontdesk.Desk, *clock) {
	t.Helper()
	c := &clock{}
	c.set(noon())
	return h.Fresh(t.Testing(), c.now), c
}

func key(tenant string, kind frontdesk.Kind, name string) frontdesk.Key {
	return frontdesk.Key{Tenant: tenant, Kind: kind, Name: name}
}

func item(k frontdesk.Key, value string, expires time.Time) frontdesk.Item {
	return frontdesk.Item{Key: k, Value: json.RawMessage(value), ExpiresAt: expires}
}

// check fails the check with the sentence when ok is false.
func check(t suite.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Fatalf(format, args...)
	}
}

func put(t suite.T, d frontdesk.Desk, p frontdesk.Put) frontdesk.Outcome {
	t.Helper()
	got, err := d.Put(context.Background(), p)
	check(t, err == nil, "putting %v: %v", p.Item.Key, err)
	return got
}

func get(t suite.T, d frontdesk.Desk, k frontdesk.Key) (frontdesk.Item, bool) {
	t.Helper()
	got, found, err := d.Get(context.Background(), k)
	check(t, err == nil, "getting %v: %v", k, err)
	return got, found
}

func expiry(t suite.T, h Harness) {
	d, c := open(t, h)
	k := key("t1", frontdesk.StatusCard, "run-1")
	ends := noon().Add(time.Minute)
	put(t, d, frontdesk.Put{Item: item(k, `{"status":"waiting"}`, ends)})
	c.set(ends.Add(-time.Nanosecond))
	got, found := get(t, d, k)
	check(t, found && string(got.Value) == `{"status":"waiting"}`, "one tick before expiry the item reads %v %s", found,
		got.Value)
	check(t, got.ExpiresAt.Equal(ends), "the item expires at %v, want %v", got.ExpiresAt, ends)
	for _, at := range []time.Time{ends, ends.Add(time.Nanosecond)} {
		c.set(at)
		_, found = get(t, d, k)
		check(t, !found, "at %v the expired item is still read", at)
	}
}

func tooLarge(t suite.T, h Harness) {
	d, _ := open(t, h)
	k := key("t1", frontdesk.ShortAnswer, "big")
	big := `"` + strings.Repeat("a", frontdesk.MaxValue) + `"`
	_, err := d.Put(context.Background(), frontdesk.Put{Item: item(k, big, noon().Add(time.Hour))})
	check(t, errors.Is(err, frontdesk.ErrRefused), "a value of %d bytes gave %v, want refused", len(big), err)
	_, found := get(t, d, k)
	check(t, !found, "a refused value was stored")
	edge := `"` + strings.Repeat("a", frontdesk.MaxValue-2) + `"`
	check(t, put(t, d, frontdesk.Put{Item: item(k, edge, noon().Add(time.Hour))}) == frontdesk.Written,
		"a value of exactly the cap was not written")
}

// race runs n callers of fn at once and gives what each answered.
func race[A any](n int, fn func(i int) A) []A {
	answers := make([]A, n)
	start := make(chan struct{})
	var done sync.WaitGroup
	for i := range n {
		done.Add(1)
		go func() {
			defer done.Done()
			<-start
			answers[i] = fn(i)
		}()
	}
	close(start)
	done.Wait()
	return answers
}

func onlyOne(t suite.T, h Harness) {
	d, _ := open(t, h)
	k := key("t1", frontdesk.WebhookDedup, "delivery-1")
	answers := race(Writers, func(i int) string {
		got, err := d.Put(context.Background(), frontdesk.Put{
			Item: item(k, fmt.Sprintf(`{"writer":%d}`, i), noon().Add(time.Hour)), OnlyIfAbsent: true,
		})
		return fmt.Sprintf("%s %v", got, err)
	})
	written := 0
	for _, answer := range answers {
		check(t, answer == "written <nil>" || answer == "exists <nil>", "a writer got %q", answer)
		if answer == "written <nil>" {
			written++
		}
	}
	check(t, written == 1, "%d writers were written, want exactly one", written)
}

func counted(t suite.T, h Harness) {
	d, _ := open(t, h)
	k := key("t1", frontdesk.RateLimit, "caller")
	failed := race(Writers, func(int) error {
		_, err := d.Increment(context.Background(), k, 1, noon().Add(time.Minute))
		return err
	})
	check(t, errors.Join(failed...) == nil, "an increment failed: %v", errors.Join(failed...))
	got, found := get(t, d, k)
	check(t, found && got.Count == Writers, "the count is %d (%v), want %d", got.Count, found, Writers)
}

func replaced(t suite.T, h Harness) {
	d, c := open(t, h)
	k := key("t1", frontdesk.WakeClaim, "wake-1")
	put(t, d, frontdesk.Put{Item: item(k, `1`, noon().Add(time.Minute)), OnlyIfAbsent: true})
	c.set(noon().Add(time.Minute))
	got := put(t, d, frontdesk.Put{Item: item(k, `2`, noon().Add(time.Hour)), OnlyIfAbsent: true})
	check(t, got == frontdesk.Written, "an only-if-absent put over an expired item answered %s", got)
	read, _ := get(t, d, k)
	check(t, string(read.Value) == `2` && read.ExpiresAt.Equal(noon().Add(time.Hour)), "the item reads %s until %v",
		read.Value, read.ExpiresAt)
	counter := key("t1", frontdesk.RateLimit, "window")
	_, _ = d.Increment(context.Background(), counter, 5, noon().Add(2*time.Minute))
	c.set(noon().Add(2 * time.Minute))
	count, err := d.Increment(context.Background(), counter, 1, noon().Add(3*time.Minute))
	check(t, err == nil && count == 1, "an increment over an expired counter gave %d (%v), want 1", count, err)
	again, _ := d.Increment(context.Background(), counter, 1, noon().Add(9*time.Minute))
	held, _ := get(t, d, counter)
	check(t, again == 2 && held.ExpiresAt.Equal(noon().Add(3*time.Minute)),
		"a live counter gave %d until %v, want 2 keeping its expiry", again, held.ExpiresAt)
}
