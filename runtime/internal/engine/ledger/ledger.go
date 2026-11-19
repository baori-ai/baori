// Package ledger is the run's one budget ledger. Before a model call it reserves the call's worst case against every
// envelope that holds the step, as one atomic act, and after the call it settles the reservation at what the call
// cost or releases it. No provider adapter checks or counts spend; every call goes through here.
package ledger

import (
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// The envelopes a reservation is checked against.
const (
	EnvelopeRun   = "run"
	EnvelopeMonth = "month"
	EnvelopeStep  = "step"
)

// The envelope fields a refusal names.
const (
	FieldMoney  = "money"
	FieldTokens = "tokens"
	FieldSteps  = "steps"
	FieldTime   = "time"
)

const nanos = 1e9

// Limit is one enforced envelope.
type Limit struct {
	Name     string
	Envelope *plan.Envelope
}

// Refusal says why a call's worst case did not fit an envelope: what the envelope already holds, spent and reserved,
// and the worst case. Reached is true when the envelope was spent before the call was even priced.
type Refusal struct {
	Envelope string
	Limit    *plan.Envelope
	Total    *events.Cost
	Worst    *events.Cost
	Reached  bool
	Field    string
	// Used says how a steps or time limit was reached, such as "taken 3 of its 3 steps".
	Used string
}

// Month is the agent's month envelope as the spend store keeps it across runs. Reserve holds the worst case when it
// fits what the month has left, atomically with every other run of the agent, and gives a refusal otherwise.
type Month interface {
	Reserve(call, step string, worst *events.Cost) *Refusal
	Settle(call string, cost *events.Cost, estimate bool)
}

type hold struct {
	step string
	cost *events.Cost
	open bool
}

// Ledger is one run's spend: the costs of the steps it saved and the holds of the calls under way or settled but not
// yet saved with their step.
type Ledger struct {
	mu     sync.Mutex
	saved  scope.Tally
	steps  map[string]*events.Cost
	order  []string
	holds  map[string]hold
	limits []Limit
	month  Month
}

// New returns a ledger enforcing the given envelopes, and the month through its store when there is one.
func New(month Month, limits ...Limit) *Ledger {
	enforced := []Limit{}
	for _, limit := range limits {
		if limit.Envelope != nil {
			enforced = append(enforced, limit)
		}
	}
	return &Ledger{holds: map[string]hold{}, steps: map[string]*events.Cost{}, limits: enforced, month: month}
}

// Count lands a step's result: its cost, the whole of what the step spent so far, takes the place of any cost it
// landed before in what the run spent, and the holds of its calls go. It says whether the cost's money fitted the
// run's currency.
func (l *Ledger) Count(step string, cost *events.Cost) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for call, held := range l.holds {
		if held.step == step {
			delete(l.holds, call)
		}
	}
	if _, seen := l.steps[step]; !seen {
		l.order = append(l.order, step)
	}
	l.steps[step] = cost
	var tally scope.Tally
	fits := true
	for _, path := range l.order {
		if !tally.Add(l.steps[path]) && path == step {
			fits = false
		}
	}
	l.saved = tally
	return fits
}

// Spent is what the run's saved steps cost, nil before any cost.
func (l *Ledger) Spent() *events.Cost {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.saved.Total()
}

// Open counts the reservations not settled or released yet.
func (l *Ledger) Open() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	open := 0
	for _, held := range l.holds {
		if held.open {
			open++
		}
	}
	return open
}

// Reserve holds a call's worst case against the run envelopes, the step's own envelope when it has one, and then the
// month, or refuses it with what did not fit. The check and the hold are one act under the ledger's lock, so two
// calls at once never both pass on the same remaining budget.
func (l *Ledger) Reserve(call, step string, worst *events.Cost, own *plan.Envelope) *Refusal {
	l.mu.Lock()
	defer l.mu.Unlock()
	limits := l.limits
	if own != nil {
		limits = append(slices.Clone(limits), Limit{Name: EnvelopeStep, Envelope: own})
	}
	for _, limit := range limits {
		if refusal := check(limit, l.total(limit.Name, step), worst); refusal != nil {
			return refusal
		}
	}
	if l.month != nil {
		if refusal := l.month.Reserve(call, step, worst); refusal != nil {
			return refusal
		}
	}
	l.holds[call] = hold{step: step, cost: worst, open: true}
	return nil
}

// Settle closes a call's reservation at what it cost, and a nil cost releases it. The settled cost stays held until
// the step's result lands with Count. A call this ledger never held, as a model callback reserved in an earlier guard
// process, is settled in the month record alone.
func (l *Ledger) Settle(call string, cost *events.Cost, estimate bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	held, ok := l.holds[call]
	if !ok && l.month != nil {
		l.month.Settle(call, cost, estimate)
	}
	if !ok || !held.open {
		return
	}
	if cost == nil {
		delete(l.holds, call)
	} else {
		l.holds[call] = hold{step: held.step, cost: cost}
	}
	if l.month != nil {
		l.month.Settle(call, cost, estimate)
	}
}

// total is what an envelope holds now: for the run, every saved cost and every hold; for a step, its own holds.
func (l *Ledger) total(envelope, step string) *events.Cost {
	var tally scope.Tally
	if envelope != EnvelopeStep {
		tally = l.saved
	}
	for _, held := range l.holds {
		if envelope != EnvelopeStep || held.step == step {
			tally.Add(held.cost)
		}
	}
	return tally.Total()
}

// check refuses a worst case that does not fit what an envelope has left.
func check(limit Limit, total, worst *events.Cost) *Refusal {
	refusal := &Refusal{Envelope: limit.Name, Limit: limit.Envelope, Total: orNone(total), Worst: worst}
	if Reached(limit.Envelope, total) != "" {
		refusal.Reached = true
		refusal.Field = reachedField(limit.Envelope, total)
		return refusal
	}
	var tally scope.Tally
	tally.Add(total)
	tally.Add(worst)
	if field := over(limit.Envelope, tally.Total()); field != "" {
		refusal.Field = field
		return refusal
	}
	return nil
}

func orNone(cost *events.Cost) *events.Cost {
	if cost == nil {
		return &events.Cost{}
	}
	return cost
}

func amountOf(cost *events.Cost) (float64, int) {
	if cost == nil {
		return 0, 0
	}
	tokens := cost.Tokens()
	if cost.Money == nil {
		return 0, tokens
	}
	return cost.Money.Amount, tokens
}

// over names the field a total goes past, money first, and is empty while the total stays within the envelope. A
// total exactly at the limit fits.
func over(envelope *plan.Envelope, total *events.Cost) string {
	amount, tokens := amountOf(total)
	if money := envelope.Money; money != nil && math.Round(amount*nanos) > math.Round(money.Amount*nanos) {
		return FieldMoney
	}
	if envelope.Tokens > 0 && tokens > envelope.Tokens {
		return FieldTokens
	}
	return ""
}

// Reached says how a spend has reached an envelope's money or tokens, money first, and is empty while it has not.
func Reached(envelope *plan.Envelope, spent *events.Cost) string {
	amount, tokens := amountOf(spent)
	if money := envelope.Money; money != nil && math.Round(amount*nanos) >= math.Round(money.Amount*nanos) {
		return fmt.Sprintf("spent %s %s of its %s %s budget", Trim(amount), money.Currency, Trim(money.Amount),
			money.Currency)
	}
	if envelope.Tokens > 0 && tokens >= envelope.Tokens {
		return fmt.Sprintf("used %d of its %d token budget", tokens, envelope.Tokens)
	}
	return ""
}

// Sentence says why the call of a step was refused, ending in what happens to the run.
func (r *Refusal) Sentence(step, ending string) string {
	who := map[string]string{EnvelopeRun: "the run", EnvelopeMonth: "the agent's month", EnvelopeStep: "step " + step}
	if r.Used != "" {
		return fmt.Sprintf("%s has %s, so step %s goes no further and %s", who[r.Envelope], r.Used, step, ending)
	}
	if r.Reached {
		return fmt.Sprintf("%s has %s, so step %s was not sent to a model and %s", who[r.Envelope],
			Reached(r.Limit, r.Total), step, ending)
	}
	return fmt.Sprintf("%s has %s, and step %s could cost up to %s, so it was not sent to a model and %s",
		who[r.Envelope], left(r.Field, r.Limit, r.Total), step, most(r.Field, r.Limit, r.Worst), ending)
}

func left(field string, envelope *plan.Envelope, total *events.Cost) string {
	amount, tokens := amountOf(total)
	if money := envelope.Money; field == FieldMoney {
		return fmt.Sprintf("%s %s left of its %s %s budget", Trim(money.Amount-amount), money.Currency,
			Trim(money.Amount), money.Currency)
	}
	return fmt.Sprintf("%d left of its %d token budget", envelope.Tokens-tokens, envelope.Tokens)
}

func most(field string, envelope *plan.Envelope, worst *events.Cost) string {
	amount, tokens := amountOf(worst)
	if money := envelope.Money; field == FieldMoney {
		return fmt.Sprintf("%s %s", Trim(amount), money.Currency)
	}
	return fmt.Sprintf("%d tokens", tokens)
}

// Trim writes an amount with at most four significant digits.
func Trim(amount float64) string {
	return fmt.Sprintf("%.4g", amount)
}

// Limited refuses the next step once an envelope's steps or time limit is reached: steps counts the steps already
// started inside it, and elapsed the time it ran, not counting time parked or waiting on a person.
func Limited(name string, limit *plan.Envelope, steps int, elapsed time.Duration) *Refusal {
	if limit == nil {
		return nil
	}
	refusal := &Refusal{Envelope: name, Limit: limit, Total: &events.Cost{}, Reached: true}
	if limit.Steps > 0 && steps >= limit.Steps {
		refusal.Field, refusal.Used = FieldSteps, fmt.Sprintf("taken %d of its %d steps", steps, limit.Steps)
		return refusal
	}
	if most := limit.Time.Value; most > 0 && elapsed >= most {
		refusal.Field, refusal.Used = FieldTime, fmt.Sprintf("run for %s of its %s", elapsed.Round(time.Second), most)
		return refusal
	}
	return nil
}
