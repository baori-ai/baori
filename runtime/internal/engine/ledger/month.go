package ledger

import (
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Spend is an agent's month envelope held in the spend store across runs. Each reservation and settlement is one entry
// under the call id the run's ledger uses; a store that cannot be read refuses every call, as a reached budget.
type Spend struct {
	Store store.Spend
	Agent string
	Run   string
	Limit *plan.Envelope
	Now   func() time.Time
	// Failed reports an entry the store could not write.
	Failed func(error)
}

var _ Month = (*Spend)(nil)

func (s *Spend) entry(kind, call, step string, cost *events.Cost) store.SpendEntry {
	now := s.Now()
	return store.SpendEntry{
		Kind: kind, Agent: s.Agent, Month: store.MonthOf(now), Run: s.Run, Step: step, Call: call, Cost: cost, At: now,
	}
}

// Reserve holds a worst case against what the month has left, with every other run of the agent.
func (s *Spend) Reserve(call, step string, worst *events.Cost) *Refusal {
	var refusal *Refusal
	_, held, err := s.Store.Reserve(s.entry(store.SpendReserve, call, step, worst), func(total store.MonthTotal) bool {
		refusal = check(Limit{Name: EnvelopeMonth, Envelope: s.Limit}, total.Cost, worst)
		return refusal == nil
	})
	if err != nil {
		return s.unreadable(err)
	}
	if !held {
		return refusal
	}
	return nil
}

// Settle records a settlement, or a release for a nil cost.
func (s *Spend) Settle(call string, cost *events.Cost, estimate bool) {
	e := s.entry(store.SpendSettle, call, "", cost)
	e.Estimate = estimate
	if cost == nil {
		e.Kind = store.SpendRelease
	}
	s.report(s.Store.Append(e))
}

// Started records one started step of the run.
func (s *Spend) Started(step string) {
	s.report(s.Store.Append(s.entry(store.SpendStep, "", step, nil)))
}

// Ran records a stretch of the run's time.
func (s *Spend) Ran(d time.Duration) {
	e := s.entry(store.SpendTime, "", "", nil)
	e.Millis = d.Milliseconds()
	s.report(s.Store.Append(e))
}

func (s *Spend) report(err error) {
	if err != nil && s.Failed != nil {
		s.Failed(err)
	}
}

// Refused says why a run of the agent may not start or go on: the month's money or tokens are reached, or its steps
// or time with what this run adds, or the record cannot be read.
func (s *Spend) Refused(steps int, elapsed time.Duration) *Refusal {
	total, err := s.Store.Month(s.Agent, store.MonthOf(s.Now()))
	if err != nil {
		return s.unreadable(err)
	}
	if Reached(s.Limit, total.Cost) != "" {
		var tally scope.Tally
		tally.Add(total.Cost)
		return &Refusal{
			Envelope: EnvelopeMonth, Limit: s.Limit, Total: orNone(tally.Total()), Reached: true,
			Field: reachedField(s.Limit, total.Cost),
		}
	}
	return Limited(EnvelopeMonth, s.Limit, total.Steps+steps, total.Time+elapsed)
}

func (s *Spend) unreadable(err error) *Refusal {
	return &Refusal{
		Envelope: EnvelopeMonth, Limit: s.Limit, Total: &events.Cost{}, Reached: true, Field: FieldMoney,
		Used: fmt.Sprintf("no readable spend record (%v), so its month budget counts as reached", err),
	}
}

// reachedField names the field a reached spend reached, money first.
func reachedField(envelope *plan.Envelope, spent *events.Cost) string {
	if envelope.Money != nil && Reached(&plan.Envelope{Money: envelope.Money}, spent) != "" {
		return FieldMoney
	}
	return FieldTokens
}
