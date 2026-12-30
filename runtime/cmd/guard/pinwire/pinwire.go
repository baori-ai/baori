// Package pinwire gives a guard on Lambda what a person chose for the waiting runs of a release: the choice is kept in
// the guard's own store, and each read of what waiting runs need says which releases are kept.
package pinwire

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/controls/pinning"
	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/keeptable"
)

// Store is the guard's SQL run database.
type Store interface {
	pinning.Runs
	TableParts() (*sql.DB, func(context.Context, bool, func(*sql.Tx) error) error, func(string) string)
}

func kept(runs Store) *keeptable.Table {
	db, _, q := runs.TableParts()
	return keeptable.New(db, q)
}

// Choose does one signed choice on the guard's own store.
func Choose(ctx context.Context, runs Store, ends control.Runs, event gateevent.Event) (gateevent.Answer, error) {
	return pinning.Choice{Runs: runs, Kept: kept(runs), Ends: ends}.Do(ctx, event)
}

// Pull marks a release a person pulled, so no waiting run goes on on it. Pulled is final.
func Pull(ctx context.Context, runs Store, event gateevent.Event) (gateevent.Answer, error) {
	at, _ := time.Parse(time.RFC3339, event.At)
	already, err := kept(runs).Pull(ctx, keeptable.Keep{Digest: event.Release, Who: event.Who, At: at})
	return gateevent.Answer{Control: event.Control, Already: already}, err
}

// Pulled reads whether a person pulled a release, from the guard's own store. No release is pulled on a store that is
// no SQL one.
func Pulled(held any) func(context.Context, string) (bool, error) {
	runs, ok := held.(Store)
	if !ok {
		return func(context.Context, string) (bool, error) { return false, nil }
	}
	return kept(runs).Pulled
}

// Mark says in an answer which of the releases waiting runs need a person keeps.
func Mark(ctx context.Context, runs Store, answer gateevent.Answer) (gateevent.Answer, error) {
	held, err := kept(runs).Load(ctx)
	if err != nil {
		return answer, err
	}
	var pins contract.PinnedRuns
	if err := json.Unmarshal(answer.Pins, &pins); err != nil {
		return answer, err
	}
	yes := true
	for i, one := range pins.Releases {
		if slices.Contains(held, string(one.ReleaseDigest)) {
			pins.Releases[i].Kept = &yes
		}
	}
	answer.Pins, err = json.Marshal(pins)
	return answer, err
}

// Event does a control on the releases waiting runs need, and gives the answer of any other as it came.
func Event(
	ctx context.Context, runs Store, ends control.Runs, event gateevent.Event, answer gateevent.Answer,
) (gateevent.Answer, error) {
	switch event.Control {
	case gateevent.ChoosePins:
		return Choose(ctx, runs, ends, event)
	case gateevent.PullRelease:
		return Pull(ctx, runs, event)
	case gateevent.ReadPins:
		return Mark(ctx, runs, answer)
	}
	return answer, nil
}
