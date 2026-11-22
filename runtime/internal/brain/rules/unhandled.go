package rules

import (
	"context"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/events"
)

// Unhandled is the no-agent rule over a Picture: a happening with no handler is counted once, when it is first
// filed, by its first touch's kind and what happened. Filing the same source event again changes nothing.
type Unhandled struct {
	brain.Picture
	// Emit gives an event to the run's event stream; its value holds ids, codes, counts and timestamps only.
	Emit func(ctx context.Context, tenant, name string, value map[string]any)
}

var _ brain.Picture = Unhandled{}

// File files a happening and, when it was new and no agent handles it, says so once.
func (u Unhandled) File(ctx context.Context, tenant string, h brain.Happening) (brain.Filed, error) {
	filed, err := u.Picture.File(ctx, tenant, h)
	if err != nil || filed.Duplicate || h.Handler != "" || u.Emit == nil {
		return filed, err
	}
	kind := "none"
	if len(h.Touches) > 0 {
		kind = h.Touches[0].Kind
	}
	u.Emit(ctx, tenant, events.NameHappeningUnhandled, map[string]any{"kind": kind, "what": h.What})
	return filed, nil
}

// Count is how many happenings no agent handled, each counted once, the number that tells Momo an agent is missing.
func (u Unhandled) Count(ctx context.Context, tenant string) (int, error) {
	counted, err := u.Unhandled(ctx, tenant)
	total := 0
	for _, each := range counted {
		total += each.Count
	}
	return total, err
}
