package held

import (
	"context"
	"log/slog"
	"sort"
	"time"

	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/heldtable"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// The bounds of one tick and of a wake that fails.
const (
	// DefaultBatch is how many due wakes one claim takes.
	DefaultBatch = 100
	// DefaultBatches is how many claims one tick makes at most, so a tick ends even under a flood of wakes.
	DefaultBatches = 10
	// DefaultRetry is how long after a failed fire a one-time wake is due again.
	DefaultRetry = time.Minute
	// MaxTries is how many fires of a one-time wake may fail before it is dropped and logged; the daily sweep
	// backstops it, as it does a wake an outside scheduler gave up on.
	MaxTries = 5
	// Every is how often the in-process loop of an always-on instance ticks.
	Every = time.Minute
)

// DueArgs gives the guard command line the repeating cloud job runs each minute.
func DueArgs() []string { return []string{"wake", "--due"} }

// Fire does one wake and gives its outcome: the guard's wakes.Handler.Handle.
type Fire func(ctx context.Context, wake wakes.Wake) (string, error)

// Ticker fires the held wakes that are due.
type Ticker struct {
	Store Store
	Fire  Fire
	Now   func() time.Time
	// Batch and Batches bound one tick; zero takes DefaultBatch and DefaultBatches.
	Batch, Batches int
	// Retry is how long after a failed fire a one-time wake is due again; zero takes DefaultRetry.
	Retry  time.Duration
	Logger *slog.Logger
}

// Tally is what one tick did.
type Tally struct {
	Fired  int
	Failed int
}

// Tick claims the due wakes in bounded batches and fires each claimed wake once. A one-time wake whose fire failed is
// held again a retry later, while its name is free, up to MaxTries; a repeating one waits for its next time. Tick is
// the guard wake --due handler.
func (t Ticker) Tick(ctx context.Context) (Tally, error) {
	batch, batches := orDefault(t.Batch, DefaultBatch), orDefault(t.Batches, DefaultBatches)
	tally := Tally{}
	for range batches {
		now := t.Now()
		rows, err := t.Store.Claim(ctx, now, batch, nextOf(now))
		if err != nil {
			return tally, err
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].Due.Before(rows[j].Due) })
		for _, row := range rows {
			tally.add(t.fire(ctx, row))
		}
		if len(rows) < batch {
			break
		}
	}
	return tally, nil
}

func (t *Tally) add(failed bool) {
	t.Fired++
	if failed {
		t.Failed++
	}
}

// fire fires one claimed wake and tells whether it failed. A failed one-time wake is held again, or dropped and
// logged after MaxTries; a restore that fails is logged, and the daily sweep backstops the wake.
func (t Ticker) fire(ctx context.Context, row heldtable.Row) bool {
	outcome, err := t.Fire(ctx, wakeOf(row))
	if err == nil || outcome != wakes.OutcomeFailed {
		return false
	}
	row.Tries++
	if row.Cadence != "" {
		return true
	}
	if row.Tries >= MaxTries {
		t.Logger.LogAttrs(ctx, slog.LevelError, "held wake dropped", slog.String("wake", row.Name),
			slog.Int("tries", row.Tries))
		return true
	}
	row.Due = t.Now().Add(t.retry())
	if err := t.Store.Restore(ctx, row); err != nil {
		t.Logger.LogAttrs(ctx, slog.LevelError, "held wake not held again", slog.String("wake", row.Name),
			slog.String("error", err.Error()))
	}
	return true
}

func (t Ticker) retry() time.Duration {
	if t.Retry <= 0 {
		return DefaultRetry
	}
	return t.Retry
}

func orDefault(value, fallback int) int {
	if value <= 0 {
		return fallback
	}
	return value
}

// Loop is the in-process ticker of an always-on instance, as on DigitalOcean: it ticks, then waits every on the
// clock, until the context ends. A tick that fails is logged and the next one tries again.
func (t Ticker) Loop(ctx context.Context, clock scheduler.Clock, every time.Duration) {
	for {
		if _, err := t.Tick(ctx); err != nil {
			t.Logger.LogAttrs(ctx, slog.LevelError, "held wakes tick failed", slog.String("error", err.Error()))
		}
		if clock.Sleep(ctx, every) != nil {
			return
		}
	}
}
