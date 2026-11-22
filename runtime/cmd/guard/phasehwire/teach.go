package phasehwire

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/learning/inbox"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

// Starter starts a run: the guard's engine.
type Starter interface {
	Start(req engine.StartRequest) (string, error)
}

// Running is what phase H takes from the guard once its engine is made: the engine Momo's teach entry starts a run
// on, and the agents' plans a teach run and every replay read.
type Running struct {
	Engine Starter
	Plans  func(agent string) (*plan.Plan, error)
}

// Replays keeps the guard's engine options, which a replay's own engine is made from (replay.Base takes only the safe
// ones), and gives them back unchanged for the guard's engine. A guard with no phase H keeps nothing.
func (w *Wired) Replays(options engine.Options) engine.Options {
	if w != nil {
		w.replays = options
	}
	return options
}

// MomoAgent is the agent Momo runs as, whose plan the teach entry starts.
const MomoAgent = "momo"

// TeachEntry is the entry a run of Momo's started by a correction names.
const TeachEntry = "teach"

// teachStore keeps a correction in learning_teach for Momo's next run.
type teachStore struct{ t learntable.Teach }

func (s teachStore) Keep(ctx context.Context, tenant string, c inbox.Correction) error {
	return s.t.Add(ctx, tenant, learntable.Teaching{
		ID: c.ID, Agent: c.Agent, Run: c.Run, Correction: string(c.Correction), TaughtBy: c.TaughtBy, At: c.At,
	})
}

// teacher starts Momo's teach entry: a run of Momo's plan, started by the person who taught, which reads the
// correction kept for it. A guard whose engine is not running yet, or that does not serve Momo, refuses.
type teacher struct{ w *Wired }

func (t teacher) Teach(_ context.Context, _ string, c inbox.Correction) (string, error) {
	running := t.w.running.Load()
	if running == nil || running.Engine == nil || running.Plans == nil {
		return "", errNoTeach
	}
	momo, err := running.Plans(MomoAgent)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errNoTeach, err)
	}
	return running.Engine.Start(engine.StartRequest{
		Plan: momo, Input: map[string]any{}, Entry: TeachEntry, Actor: events.Actor{Kind: events.ActorUser, Name: c.TaughtBy},
	})
}

func deliveryOf(
	route entries.Route, r *http.Request, body []byte, now time.Time, env func(string) string,
) door.Delivery {
	return door.Delivery{Route: route, Header: r.Header, Body: body, Now: now, Env: env, Request: r}
}
