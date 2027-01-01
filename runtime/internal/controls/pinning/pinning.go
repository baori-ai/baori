// Package pinning does what a person chooses for the waiting runs of one release: keep them beside one version more, or
// cancel them. A cancel ends waiting runs as stopped and sends nothing, and leaves a run whose write has no known
// outcome, which a person settles first.
package pinning

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/engine/replay"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/keeptable"
)

// page bounds one read of the runs of a release, and MostRuns how many one cancel goes through, so it ends within the
// time a gate waits.
const (
	page     = 100
	MostRuns = 500
)

// asked is the end of the name a run's record gives to who cancelled it.
const asked = " through the location gate"

// Runs is the run database as a choice reads it.
type Runs interface {
	replay.Records
	PinnedRuns() (store.PinnedRuns, error)
	RunsOn(digest, after string, limit int) ([]string, error)
}

// Kept is the releases a person keeps.
type Kept interface {
	Load(ctx context.Context) ([]string, error)
	Keep(ctx context.Context, keep keeptable.Keep, needed []string) error
}

// Choice is what a guard does a person's choice with: its runs, the kept releases, and the engine that ends a run.
type Choice struct {
	Runs Runs
	Kept Kept
	Ends control.Runs
}

// Do does one choice.
func (c Choice) Do(ctx context.Context, event gateevent.Event) (gateevent.Answer, error) {
	answer := gateevent.Answer{Control: event.Control}
	if event.Choice == gateevent.Cancel {
		return c.cancel(ctx, event, answer)
	}
	return c.keep(ctx, event, answer)
}

// keep keeps a release that holds waiting runs. One kept before, or with no such run, changes nothing.
func (c Choice) keep(ctx context.Context, event gateevent.Event, answer gateevent.Answer) (gateevent.Answer, error) {
	found, err := c.Runs.PinnedRuns()
	if err != nil {
		return answer, err
	}
	held, err := c.Kept.Load(ctx)
	if err != nil {
		return answer, err
	}
	needed, room := []string{}, gateevent.MostOlder-gateevent.OlderReleases
	for _, one := range found.Releases {
		needed = append(needed, one.Digest)
		if slices.Contains(held, one.Digest) {
			room--
		}
	}
	answer.Already = slices.Contains(held, event.Release) || !slices.Contains(needed, event.Release)
	if answer.Full = !answer.Already && room <= 0; answer.Already || answer.Full {
		return answer, nil
	}
	at, _ := time.Parse(time.RFC3339, event.At)
	return answer, c.Kept.Keep(ctx, keeptable.Keep{Digest: event.Release, Who: event.Who, At: at}, needed)
}

// cancel ends the waiting, parked, queued and held runs of a release. A run that is running goes on.
func (c Choice) cancel(ctx context.Context, event gateevent.Event, answer gateevent.Answer) (gateevent.Answer, error) {
	verdict := seams.Verdict{
		Outcome: seams.OutcomeCancel, Action: store.ControlCancel, Name: "Cancel", Who: event.Who + asked,
	}
	for after := ""; ; {
		ids, err := c.Runs.RunsOn(event.Release, after, page)
		if err != nil {
			return answer, err
		}
		for _, id := range ids {
			if err := errors.Join(ctx.Err(), c.end(id, verdict, &answer)); err != nil {
				return answer, fmt.Errorf("cancelling run %s: %w", id, err)
			}
		}
		if len(ids) < page {
			return answer, nil
		}
		if after = ids[len(ids)-1]; answer.Ended+len(answer.Stays) >= MostRuns {
			answer.More = true
			return answer, nil
		}
	}
}

func (c Choice) end(id string, verdict seams.Verdict, answer *gateevent.Answer) error {
	open, err := replay.Unsettled(c.Runs, id)
	switch {
	case err != nil:
		return err
	case len(open) > 0:
		answer.Stays = append(answer.Stays, id)
		return nil
	}
	if _, err := c.Ends.Act(id, verdict); err != nil {
		return err
	}
	run, _, err := c.Runs.LoadRun(id)
	if err == nil && run.Status == store.RunStopped {
		answer.Ended++
	}
	return err
}
