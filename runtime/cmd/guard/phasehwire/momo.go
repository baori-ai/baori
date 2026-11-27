package phasehwire

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/apply"
	"github.com/baori-ai/baori/runtime/internal/learning/brief"
	"github.com/baori-ai/baori/runtime/internal/learning/cases"
	"github.com/baori-ai/baori/runtime/internal/learning/fleet"
	"github.com/baori-ai/baori/runtime/internal/learning/health"
	"github.com/baori-ai/baori/runtime/internal/learning/inbox"
	"github.com/baori-ai/baori/runtime/internal/learning/lessons"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/replay"
	"github.com/baori-ai/baori/runtime/internal/learning/rewrite"
	"github.com/baori-ai/baori/runtime/internal/learning/signals"
	momoswitch "github.com/baori-ai/baori/runtime/internal/learning/switch"
	"github.com/baori-ai/baori/runtime/internal/learning/tickets"
	"github.com/baori-ai/baori/runtime/internal/learning/tools"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

// errNoReplay fails a proof closed when the guard runs no replay.
var errNoReplay = errors.New("this guard runs no replay, so no proof passes")

// momo is Momo's stores and services as wired.
type momo struct {
	lessons  *learntable.Lessons
	cases    learntable.Cases
	tickets  learntable.Tickets
	switches learntable.Switches
	answerer brief.Answerer
	outbox   tickets.Outbox
	hook     tickets.Hook
	reports  health.Keeper
	sw       momoswitch.Deps
	apply    apply.Deps
}

func (w *Wired) wireMomo() error {
	m := &w.momo
	m.lessons, m.cases = learntable.NewLessons(w.d), learntable.Cases{D: w.d, Now: w.in.Clock}
	m.tickets, m.switches = learntable.Tickets{D: w.d}, learntable.Switches{D: w.d}
	runs := learning.StoreRuns{Store: w.in.Store}
	m.answerer = brief.Answerer{Lessons: m.lessons, Approvals: w.in.Store}
	m.outbox = tickets.Outbox{
		Lessons: m.lessons, Cases: m.cases, Store: m.tickets, Sender: w.ticketSender(),
		Connection: ticketConnection(w.in.Learning), Now: w.in.Clock,
	}
	m.hook = tickets.Hook{
		Lessons: m.lessons, Store: m.tickets, Connection: ticketConnection(w.in.Learning),
		Now: w.in.Clock,
	}
	reviewer := fleet.Reviewer{
		Numbers: m.lessons, Open: m.lessons, Profiles: fleet.RunProfiles{Runs: runs, Agents: w.agentsOf},
		Top: w.in.Learning.FleetTop,
	}
	m.reports = health.Keeper{Shelf: learntable.Reports{D: w.d}, Maker: health.Maker{
		Lessons: m.lessons, Ledger: ledger{learntable.Ledger{D: w.d}}, Fleet: fleetTop{reviewer, w.in.Clock},
		Agents: w.agentsOf, Weeks: w.in.Learning.Weeks, Factor: w.in.Learning.AnomalyFactor, Top: w.in.Learning.FleetTop,
	}}
	m.sw = momoswitch.Deps{
		Entitlement: w.entitlement(), Switches: m.switches, Roster: roster{w}, Settings: w.in.Learning, Now: w.in.Clock,
	}
	emitter := runEvents{w.in.Store}
	replayer := replay.Replayer{Runner: replayRunner{w}, Cases: m.cases}
	m.apply = apply.Deps{
		Lessons: m.lessons, Approvals: w.in.Store, Layer: w.Layer, Replay: replayer, Tickets: kept{w},
		Rewriter: rewrite.Rewriter{
			Layer: w.Layer, Reader: rewrite.SetReader{Layer: w.Layer, Documents: w.knowledgeDriver()},
			Proofs: replayer, Events: emitter,
		},
		Guard: apply.LimitCheck{Live: limits(w.in.Limits)}, Events: emitter, Now: w.in.Clock,
	}
	w.Store = inbox.NewAnswers(inbox.Answers{
		Store: w.in.Store, Lessons: m.lessons, People: w.in.People, Settle: m.answerer, Clock: w.in.Clock,
	})
	return w.registerMomo(runs, reviewer)
}

func (w *Wired) registerMomo(runs learning.StoreRuns, reviewer fleet.Reviewer) error {
	m := &w.momo
	scanner := &signals.Scanner{Runs: runs, Store: m.lessons, Keeper: &cases.Keeper{Store: m.cases}, Clock: w.in.Clock}
	proposer := &lessons.Proposer{
		Store: m.lessons, Names: lessons.RunNames{Runs: runs}, Clock: w.in.Clock,
		Proposed: w.opened,
	}
	return errors.Join(
		tools.Register(w.Registry, tools.Deps{
			Scanner: scanner, Cases: m.cases, Lessons: m.lessons, Proposer: proposer, Reviewer: reviewer,
			Open: m.lessons, Profiles: reviewer.Profiles, Clock: w.in.Clock,
			Settings: func(context.Context, string) learning.Settings { return w.in.Learning },
			Capacity: func(context.Context, string, string) int { return weeklyPages },
		}),
		apply.Register(w.Registry, m.apply),
		brief.Register(w.Registry, brief.Deps{
			Lessons: m.lessons, Cases: m.cases, Answers: m.answerer, Tickets: m.outbox, Reports: m.reports,
			Now: w.in.Clock, Tenant: w.tenantOf,
		}),
		momoswitch.Register(w.Registry, m.sw),
	)
}

// ProposalPath is the path of a proposal's approval on Momo's run.
const ProposalPath = "proposals"

// errNoMomoRun refuses a proposal made outside a run of Momo's, as its approval opens on that run.
var errNoMomoRun = errors.New("a lesson is proposed from a run of Momo's, which opens its approval")

// opened opens a proposed lesson's approval on Momo's run, in the one approval inbox (FR-21), and keeps the lesson
// waiting on it.
func (w *Wired) opened(ctx context.Context, tenant string, l learning.Lesson) (learning.Lesson, error) {
	caller, called := builtin.CallerOf(ctx)
	if !called || caller.Run == "" {
		return l, errNoMomoRun
	}
	approval := inbox.Proposal(l, "apr_"+l.ID, caller.Run, ProposalPath, w.in.now())
	if err := w.in.Store.CreateApproval(approval); err != nil {
		return l, fmt.Errorf("opening the approval of lesson %s: %w", l.ID, err)
	}
	l.Approval, l.Run, l.State = approval.ID, caller.Run, learning.StateWaiting
	return l, w.momo.lessons.Save(ctx, tenant, l)
}

// weeklyPages is how many pages of runs one agent's weekly budget stands for: 10,000 runs a week paged 100.
const weeklyPages = 100

func ticketConnection(s learning.Settings) string {
	if s.Tickets == nil {
		return momoswitch.ConsoleTickets
	}
	return *s.Tickets
}

// ticketSender is the Jira sender of the ticket connection config/learning.ts names, or none, the console, when it
// names none.
func (w *Wired) ticketSender() learning.TicketSender {
	if w.in.Learning.Tickets == nil || w.in.Live == nil {
		return nil
	}
	return &tickets.Sender{Connection: *w.in.Learning.Tickets, Tools: w.in.Tools, Caller: w.in.Live}
}

// entitlement is Momo's licence check (I34, AF-D169): Momo is the first store agent, so it reads its own licence
// document from the licence folder, verified against Momo's Eliyce licence key, and never the module.momo grant of
// the permission snapshot. It allows Momo without a licence only when the guard runs under baori dev.
func (w *Wired) entitlement() learning.Entitlement {
	return licence.Of(w.in.Env, w.in.Dev)
}

// replayRunner runs a trial on an engine of its own, made from the guard's once it runs; before that every proof
// fails closed.
type replayRunner struct{ w *Wired }

func (r replayRunner) Run(ctx context.Context, t replay.Trial) (json.RawMessage, error) {
	running := r.w.running.Load()
	if running == nil {
		return nil, errNoReplay
	}
	return replay.Base{
		Plans: running.Plans, Engine: r.w.replays, Knowledge: r.w.in.Knowledge, Memory: r.w.in.Memory,
	}.Runner().Run(ctx, t)
}

// runEvents appends an event to a run of the run database: apply's lesson.applied, lesson.ticketed and
// lesson.rewrite_failed on Momo's run.
type runEvents struct {
	store interface {
		AppendEvent(runID string, e events.Event) (int, error)
	}
}

func (r runEvents) Emit(_ context.Context, run string, e events.Event) error {
	e.RunID = run
	_, err := r.store.AppendEvent(run, e)
	return err
}
