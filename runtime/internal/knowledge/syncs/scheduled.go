package syncs

import (
	"context"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// Payer is the agent whose month budget pays for a scheduled sync's embeddings, and that budget.
type Payer struct {
	Agent string
	Month *plan.Envelope
}

// Scheduled runs a sync the clock started: it reads only what is new, changed or waiting, and embeds a document only
// when the payer's month budget left holds its worst case at the pinned rate. A document the budget cannot hold is
// kept for search by words and its passages wait, with the reason in the audit. Nothing unchanged is embedded again,
// so a changed embedding model never starts a full re-read on the schedule.
func (s *Service) Scheduled(ctx context.Context, name string, payer Payer) (Applied, error) {
	set, err := s.lock(name)
	if err != nil {
		return Applied{}, err
	}
	defer s.unlock(name)
	held, free, err := s.lease(ctx, name)
	if err != nil {
		return Applied{}, err
	}
	applied, err := s.scheduled(held, set, payer)
	if free() {
		return applied, fmt.Errorf("%w: %s: its sync lease was lost to another guard process, so the sync stopped",
			knowledge.ErrSyncing, name)
	}
	return applied, err
}

func (s *Service) scheduled(ctx context.Context, set *plan.Step, payer Payer) (Applied, error) {
	planned, err := knowledge.Plan(ctx, s.Driver, set, s.sourcesOf(set), s.pricingOf(set))
	if err != nil {
		return Applied{}, err
	}
	run, err := s.begin(set.Set, "schedule")
	if err != nil {
		return Applied{}, err
	}
	applied, err := s.applyRun(ctx, run, planned, s.metered(set, payer), nil, 0)
	event := planned.Event(applied)
	event["trigger"] = "schedule"
	s.audit(ctx, event)
	s.end(run, applied, err)
	return Applied{Run: run.ID, Report: planned.Report, Applied: applied}, err
}

// Running says whether a sync of the set is running now, in this guard process or, through its lease, in another.
func (s *Service) Running(name string) bool {
	s.mu.Lock()
	running := s.running[name]
	s.mu.Unlock()
	return running || s.leasedElsewhere(name)
}

// metered is the set's embedder behind the payer's month budget: each call reserves its worst case first, then
// settles what it cost. With no spend record or no embedder nothing is embedded.
func (s *Service) metered(set *plan.Step, payer Payer) knowledge.Embedder {
	pricing := s.pricingOf(set)
	if s.Embed == nil || s.Spend == nil || pricing == nil {
		return nil
	}
	embed := s.Embed(set)
	if embed == nil {
		return nil
	}
	now := s.now
	month := &ledger.Spend{Store: s.Spend, Agent: AgentOf(set.Set), Run: "sync_" + set.Set, Limit: payer.Month, Now: now}
	calls := 0
	return func(ctx context.Context, texts []string) ([][]float64, *events.Cost, error) {
		calls++
		call := fmt.Sprintf("sync_%s_%d_%d", set.Set, now().UnixNano(), calls)
		if refusal := month.Reserve(call, "sync:"+set.Set, pricing.Cost(knowledge.WorstTokens(texts))); refusal != nil {
			return nil, nil, knowledge.ErrOverBudget
		}
		vectors, cost, err := embed(ctx, texts)
		month.Settle(call, cost, false)
		return vectors, cost, err
	}
}
