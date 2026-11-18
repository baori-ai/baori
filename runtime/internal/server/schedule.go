package server

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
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

// Routes are the schedule and sync routes routed now, swapped with the plans. A sync route is left out when the
// guard keeps no knowledge store to sync into.
func (g Scheduled) Routes() []entries.Route {
	table := g.s.options.Entries.Table()
	routes := table.OfKind(entries.KindSchedule)
	if g.s.options.Syncs != nil {
		routes = append(routes, table.OfKind(entries.KindSync)...)
	}
	return routes
}

// StartScheduled starts a run with input {} and the schedule as its actor, or for a sync route the set's sync, paid
// from the month budget of the agent the route names.
func (g Scheduled) StartScheduled(route entries.Route) error {
	if g.controlled(route) {
		return nil
	}
	if route.Kind == entries.KindSync {
		return g.startSync(route)
	}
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

func (g Scheduled) startSync(route entries.Route) error {
	payer := syncs.Payer{Agent: route.Agent}
	if loaded, err := g.s.options.Plans.Lookup(route.Agent); err == nil && loaded.Budget != nil {
		payer.Month = loaded.Budget.Month
	}
	_, err := g.s.options.Syncs.Scheduled(context.Background(), route.Set, payer)
	if err != nil {
		g.s.options.Logger.Warn("a scheduled sync did not finish", "set", route.Set, "error", err)
	}
	return err
}

// StillGoing says whether a run this schedule started, or the sync of its set, has not ended yet.
func (g Scheduled) StillGoing(route entries.Route) bool {
	if route.Kind == entries.KindSync {
		return g.s.options.Syncs.Running(route.Set)
	}
	runs, err := g.s.options.Store.Runs("")
	if err != nil {
		return true
	}
	live := []string{store.RunRunning, store.RunWaiting, store.RunParked, store.RunQueued, store.RunHeld}
	return slices.ContainsFunc(runs, func(run store.Run) bool {
		return run.Agent == route.Agent && run.Entry == entryOf(route) && slices.Contains(live, run.Status)
	})
}

// controlled is the one check of a schedule time against the control in force, for the in-process scheduler and the
// outside wake alike: under Pause the time is recorded as skipped, under Stop and Emergency stop schedules are off and
// the time starts nothing and is logged. A state that cannot be read starts nothing.
func (g Scheduled) controlled(route entries.Route) bool {
	if g.s.options.Controls == nil {
		return false
	}
	now := g.s.now()
	verdict, err := g.s.options.Controls.Verdict(seams.ColumnSchedules)
	if err != nil {
		g.s.options.Logger.Warn("a schedule time started nothing, as the control state could not be read",
			"route", entryOf(route), "at", now, "error", err)
		return true
	}
	switch verdict.Outcome {
	case seams.OutcomeSkip:
		g.Skip(route, now, scheduler.Paused)
		return true
	case seams.OutcomeOff:
		g.s.options.Logger.Info("a schedule time started nothing, as schedules are off", "route", entryOf(route),
			"at", now, "control", verdict.Name)
		return true
	}
	return false
}
