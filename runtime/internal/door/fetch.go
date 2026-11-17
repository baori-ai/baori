package door

import (
	"context"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// FetchFailed is the sentence for a hint notice whose item the guard could not read, answered so the sender resends.
const FetchFailed = "The item this notice names could not be read from its sender, so nothing was started or kept. " +
	"Send the notice again in a moment."

// FetchTimeout bounds the guard's read of the item a hint notice names.
const FetchTimeout = 10 * time.Second

// HintPerMinute is how many hint notices of one connection the guard reads an item for in a minute, when the route
// states no limit.
const HintPerMinute = 60

// Fetcher reads the item a hint notice names with its route's fetch tool, given the input the notice carries.
type Fetcher func(ctx context.Context, route entries.Route, input any) (any, error)

// Confirm reads the item a hint notice names before any repeat record is claimed, when the route's package names the
// fields of its state and the guard can reach the sender. The notice's connection spends a token first, so forged
// notices cannot drive unbounded reads. A read that fails answers 503 and keeps nothing, so the sender resends; a read
// that answers keys the repeat on the id and the state it shows, so a notice for a state already seen starts no run
// and a forged notice cannot use up the record of a later change. Any other delivery passes as it is.
func (d *Door) Confirm(ctx context.Context, delivery Delivery, got Received) Received {
	route := delivery.Route
	if route.Signing.Scheme != signing.SchemeHint || len(route.Signing.State) == 0 || d.Fetch == nil {
		return got
	}
	if over, refusedNow := d.hintOverLimit(route, delivery.Now); refusedNow {
		return over
	}
	ctx, cancel := context.WithTimeout(ctx, FetchTimeout)
	defer cancel()
	item, err := d.Fetch(ctx, route, got.Input)
	if err != nil {
		return turnedAway(http.StatusServiceUnavailable, FetchFailed, "the item could not be fetched")
	}
	fields, _ := item.(map[string]any)
	key := got.DeliveryID
	for _, field := range route.Signing.State {
		key += ":" + idOf(fieldAt(fields, field))
	}
	got.DeliveryID, got.keyed = key, []byte(key)
	return got
}

// hintOverLimit spends a token of the connection's hint bucket: the route's own limit, or HintPerMinute.
func (d *Door) hintOverLimit(route entries.Route, now time.Time) (Received, bool) {
	limit := entries.RateLimit{Count: HintPerMinute, Per: perMinute}
	if route.RateLimit != nil {
		limit = *route.RateLimit
	}
	bucket := entries.Route{Kind: signing.SchemeHint, Address: route.Signing.Connection, RateLimit: &limit}
	return d.overLimitOf("hint:"+route.Signing.Connection, bucket, now, true)
}
