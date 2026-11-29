// Package held is the wakes.Scheduler of a cloud with no scheduler Baori drives per wake, chief ruling OQ-N (a): each
// wake is held under its name in the run database, and a tick fires the due ones. On Azure and Google Cloud one
// repeating cloud job runs guard wake --due each minute, which ticks once; on DigitalOcean the always-on instance's
// own loop ticks about every minute. A wake is unique by its name: arming it again replaces it, and cancelling it
// deletes it. A fired or cancelled wake leaves no row behind.
package held

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/heldtable"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// ErrNoNextTime marks a repeating wake whose cadence never fires again, so nothing was held.
var ErrNoNextTime = errors.New("the cadence has no next time")

// Store is the held wakes table: sqlstore/heldtable over the run database.
type Store interface {
	Upsert(ctx context.Context, row heldtable.Row) error
	Restore(ctx context.Context, row heldtable.Row) error
	Cancel(ctx context.Context, name string) error
	Claim(ctx context.Context, now time.Time, limit int, next func(heldtable.Row) time.Time) ([]heldtable.Row, error)
}

// Scheduler holds wakes in the run database for a tick to fire.
type Scheduler struct {
	Store Store
	Now   func() time.Time
}

var _ wakes.Scheduler = Scheduler{}

// Once holds a one-time wake under its name at its time; a time already past is fired by the next tick.
func (s Scheduler) Once(ctx context.Context, wake wakes.Wake) error {
	row, err := rowOf(wake)
	if err != nil {
		return err
	}
	return s.Store.Upsert(ctx, row)
}

// Repeat holds a repeating wake under its name at the cadence's next time after now, with the cadence kept so each
// claim holds it again at the time after.
func (s Scheduler) Repeat(ctx context.Context, wake wakes.Wake, cadence entries.Schedule) error {
	row, err := rowOf(wake)
	if err != nil {
		return err
	}
	text, _ := json.Marshal(cadence) //nolint:errchkjson // a schedule is plain fields and always encodes
	row.Cadence = string(text)
	row.Due = scheduler.Next(cadence, s.Now())
	if row.Due.IsZero() {
		return fmt.Errorf("%w: the wake %s is not held", ErrNoNextTime, wake.Name)
	}
	return s.Store.Upsert(ctx, row)
}

// Cancel deletes the wake held under the wake's name; one not held counts as cancelled.
func (s Scheduler) Cancel(ctx context.Context, wake wakes.Wake) error {
	return s.Store.Cancel(ctx, wake.Name)
}

// rowOf checks a wake as a delivered one would be checked, kind, name and step, and gives its row.
func rowOf(wake wakes.Wake) (heldtable.Row, error) {
	if _, err := wakes.Parse(payloadOf(wake)); err != nil {
		return heldtable.Row{}, fmt.Errorf("the wake is not held: %w", err)
	}
	row := heldtable.Row{Name: wake.Name, Kind: wake.Kind, Due: wake.At.UTC()}
	if wake.Step != nil {
		text, _ := json.Marshal(wake.Step) //nolint:errchkjson // a step key is plain fields and always encodes
		row.Step = string(text)
	}
	return row, nil
}

func payloadOf(wake wakes.Wake) []byte {
	at := wake.At.UTC()
	if at.IsZero() {
		at = time.Unix(0, 0).UTC()
	}
	text, _ := json.Marshal(wakes.Payload{ //nolint:errchkjson // a payload is plain fields and always encodes
		Kind: wake.Kind, Name: wake.Name, At: at.Format(time.RFC3339), Step: wake.Step,
	})
	return text
}

// wakeOf is the wake a claimed row fires, at its due time.
func wakeOf(row heldtable.Row) wakes.Wake {
	wake := wakes.Wake{Kind: row.Kind, Name: row.Name, At: row.Due.UTC()}
	if row.Step != "" {
		var step wakes.StepKey
		if json.Unmarshal([]byte(row.Step), &step) == nil {
			wake.Step = &step
		}
	}
	return wake
}

// nextOf is a claimed repeating row's next time: the cadence's first time after now, so a late tick never holds a
// time already past.
func nextOf(now time.Time) func(heldtable.Row) time.Time {
	return func(row heldtable.Row) time.Time {
		var cadence entries.Schedule
		if json.Unmarshal([]byte(row.Cadence), &cadence) != nil {
			return time.Time{}
		}
		return scheduler.Next(cadence, now)
	}
}
