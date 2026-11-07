package server

import (
	"fmt"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Scheduled is the guard's side of the scheduler: it starts through the one checked start, as the system.
type Scheduled struct {
	s *Server
}

// Scheduled gives the scheduler its way into this guard.
func (s *Server) Scheduled() Scheduled {
	return Scheduled{s: s}
}

func entryOf(route entries.Route) string {
	return route.Kind + " " + route.Address
}

// Routes are the schedule routes routed now, swapped with the plans.
func (g Scheduled) Routes() []entries.Route {
	return g.s.options.Entries.Table().OfKind(entries.KindSchedule)
}

// StartScheduled starts a run with input {} and the schedule as its actor.
func (g Scheduled) StartScheduled(route entries.Route) error {
	actor := events.Actor{Kind: events.ActorSystem, Name: "schedule:" + route.Agent}
	_, err := g.s.startThrough(route, actor, runRequest{Agent: route.Agent, Input: map[string]any{}})
	if err != nil {
		g.s.options.Logger.Warn("a scheduled run did not start", "agent", route.Agent, "error", err)
	}
	return err
}

// Skip records a scheduled time that started nothing, as a run the run list shows with its reason.
func (g Scheduled) Skip(route entries.Route, at time.Time, reason string) {
	run := store.Run{
		ID: fmt.Sprintf("run_skipped_%s_%d", route.Agent, at.Unix()), Agent: route.Agent, Status: store.RunSkipped,
		Created: at, Actor: events.Actor{Kind: events.ActorSystem, Name: "schedule:" + route.Agent},
		Entry: entryOf(route), Reason: reason, Mode: g.s.options.Mode,
	}
	if err := g.s.options.Store.CreateRun(run); err != nil {
		g.s.options.Logger.Warn("a skipped scheduled time was not recorded", "agent", route.Agent, "error", err)
	}
}

// StillGoing says whether a run this schedule started has not ended yet.
func (g Scheduled) StillGoing(route entries.Route) bool {
	runs, err := g.s.options.Store.Runs("")
	if err != nil {
		return true
	}
	live := []string{store.RunRunning, store.RunWaiting, store.RunParked}
	return slices.ContainsFunc(runs, func(run store.Run) bool {
		return run.Agent == route.Agent && run.Entry == entryOf(route) && slices.Contains(live, run.Status)
	})
}
