// Package rules holds the Brain's two rules, both pure code: a thing with a holder and an old since is stuck and
// flagged once, and a happening with no agent to handle it is counted once. The events they give carry ids, codes and
// counts only.
package rules

import (
	"context"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/events"
)

// Flagger flags a stuck thing once per since value, and says whether this call flagged it.
type Flagger interface {
	FlagStuck(ctx context.Context, tenant, thing string, since, at time.Time) (bool, error)
}

// Stuck is the stuck rule: a thing whose holder is not nobody and whose since is at least its kind's stuck age old.
// It is scanned daily, or with the weekly brief, never on an intake tick.
type Stuck struct {
	Picture brain.Picture
	Flags   Flagger
	Now     func() time.Time
	// Emit gives an event to the run's event stream; its value holds ids, codes, counts and timestamps only.
	Emit func(ctx context.Context, tenant, name string, value map[string]any)
}

// Scan flags every stuck thing not flagged for its since value yet and gives those it flagged now. A thing stays
// flagged once until its holder or its since changes.
func (s Stuck) Scan(ctx context.Context, tenant string) ([]brain.Stuck, error) {
	now := s.Now()
	stuck, err := s.Picture.Stuck(ctx, tenant, now)
	if err != nil {
		return nil, err
	}
	fresh := []brain.Stuck{}
	for _, item := range stuck {
		flagged, err := s.Flags.FlagStuck(ctx, tenant, item.Thing.ID, item.Thing.Since, now)
		if err != nil {
			return fresh, err
		}
		if !flagged {
			continue
		}
		fresh = append(fresh, item)
		if s.Emit != nil {
			s.Emit(ctx, tenant, events.NameThingStuck, map[string]any{
				"thing": item.Thing.ID, "kind": item.Thing.Kind, "days": item.Days,
			})
		}
	}
	return fresh, nil
}
