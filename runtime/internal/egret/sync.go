package egret

import (
	"context"
	"encoding/json"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// The intervals the sync loop keeps: a default when Egret names none, the fast interval while someone waits, the fast
// window's length, the smallest and largest backoff, and the spread fraction a random jitter stays within.
const (
	defaultInterval = time.Minute
	fastInterval    = 5 * time.Second
	fastWindow      = 5 * time.Minute
	minBackoff      = 5 * time.Second
	maxBackoff      = 30 * time.Minute
	spread          = 0.1
)

// Connector is the server-path connector: it runs the sync loop over the in-process timers (wakes.Inside and the
// scheduler) and reads time through the engine clock seam. It holds the client, the store and the random source the
// spread and backoff draw on.
type Connector struct {
	client    *Client
	store     Store
	clock     seams.Clock
	wakes     wakes.Scheduler
	random    func() float64
	fastUntil time.Time
	backoff   time.Duration
	lastSeen  time.Time
}

// NewConnector returns a connector over a client, a store, the engine clock seam, the in-process wake scheduler and a
// random source. The wake scheduler is wakes.Inside on the server path, which arms nothing.
func NewConnector(client *Client, store Store, clock seams.Clock, timers wakes.Scheduler,
	random func() float64,
) *Connector {
	return &Connector{client: client, store: store, clock: clock, wakes: timers, random: random}
}

// BeginFast opens the fast window: for up to five minutes the connector syncs every few seconds while someone waits.
func (c *Connector) BeginFast(now time.Time) {
	c.fastUntil = now.Add(fastWindow)
}

// Next is the wait before the next sync after a reply: the fast interval while the fast window is open, otherwise the
// interval the reply names or the default, each with a random spread. A reply resets the backoff.
func (c *Connector) Next(reply Reply, now time.Time) time.Duration {
	c.backoff = 0
	if now.Before(c.fastUntil) {
		return c.spread(fastInterval)
	}
	base := defaultInterval
	if reply.IntervalSeconds > 0 {
		base = time.Duration(reply.IntervalSeconds) * time.Second
	}
	return c.spread(base)
}

// Backoff is the wait after a failed sync: the backoff doubles each time within the ceiling, floored by any Retry-After
// the reply named, with a random spread.
func (c *Connector) Backoff(reply Reply, now time.Time) time.Duration {
	_ = now
	if c.backoff == 0 {
		c.backoff = minBackoff
	} else {
		c.backoff = min(2*c.backoff, maxBackoff)
	}
	wait := c.backoff
	if after := time.Duration(reply.RetryAfter) * time.Second; after > wait {
		wait = after
	}
	return c.spread(wait)
}

func (c *Connector) spread(base time.Duration) time.Duration {
	r := 0.5
	if c.random != nil {
		r = c.random()
	}
	factor := 1 + spread*(2*r-1)
	return time.Duration(float64(base) * factor)
}

// Health reports the connector's health from its last successful sync and the clock.
func (c *Connector) Health() Health {
	return healthAt(c.lastSeen, c.clock.Now())
}

// Sync sends one observed-state report and reads the reply, recording the time it was last seen. It gives the reply and
// the wait before the next sync, from the reply on success and the backoff on failure.
func (c *Connector) Sync(ctx context.Context, report ObservedState) (Reply, time.Duration, error) {
	body, err := encodeReport(report)
	if err != nil {
		return Reply{}, c.Backoff(Reply{}, c.clock.Now()), err
	}
	call := Call{IdempotencyKey: c.nonceKey(report), ContractVersion: ContractVersion, Body: body}
	reply, err := c.client.Post(ctx, call, "/connector/sync")
	now := c.clock.Now()
	if err != nil {
		return reply, c.Backoff(reply, now), err
	}
	c.lastSeen = now
	return reply, c.Next(reply, now), nil
}

func encodeReport(report ObservedState) ([]byte, error) {
	if err := report.Valid(); err != nil {
		return nil, err
	}
	body, err := json.Marshal(report)
	if err != nil {
		return nil, err
	}
	if len(body) > MaxBody {
		return nil, ErrRefused
	}
	return body, nil
}

func (c *Connector) nonceKey(report ObservedState) string {
	return keys.Hash(report.Environment + ":" + keys.Hash(string(mustEncode(report))))
}

func mustEncode(report ObservedState) []byte {
	body, _ := json.Marshal(report)
	return body
}

// The health codes the connector reports. They are codes, never text.
const (
	HealthOK      = "ok"
	HealthStale   = "stale"
	HealthUnknown = "unknown"
)

// staleAfter is how long after the last successful sync the connector counts as stale.
const staleAfter = 15 * time.Minute

// Health is the connector's own health: a code and when it was last seen by Egret.
type Health struct {
	Code     string    `json:"code"`
	LastSeen time.Time `json:"last_seen"`
}

// healthAt builds the health from the last seen time and now: unknown with no last seen, stale past the window, ok
// otherwise.
func healthAt(lastSeen, now time.Time) Health {
	switch {
	case lastSeen.IsZero():
		return Health{Code: HealthUnknown}
	case now.Sub(lastSeen) > staleAfter:
		return Health{Code: HealthStale, LastSeen: lastSeen}
	default:
		return Health{Code: HealthOK, LastSeen: lastSeen}
	}
}
