package engine

import (
	"maps"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// scope is a run's context: the input and each finished step's output under its key. It is rebuilt from the store on
// resume, because finished steps replay their saved results into it.
type scope struct {
	mu        sync.Mutex
	values    map[string]any
	untrusted map[string]bool
	failed    map[string][]failedStep
}

func newScope(input any) *scope {
	return &scope{values: map[string]any{"input": input}, untrusted: map[string]bool{}, failed: map[string][]failedStep{}}
}

func (s *scope) set(key string, value any, untrusted bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[key] = value
	s.untrusted[key] = untrusted
	delete(s.failed, key)
}

// recordFailed says a key has no answer to read, because of these steps. The worker sees nothing of it: its context
// holds the null it always did.
func (s *scope) recordFailed(key string, steps ...failedStep) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failed[key] = steps
}

func (s *scope) recordFailedIfEmpty(step failedStep) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, held := s.values[step.key]; !held {
		s.failed[step.key] = append(s.failed[step.key], step)
	}
}

// failedReads lists the failed steps a condition reads, matched by the key its reads start with; with partial reads,
// every failed step in this context.
func (s *scope) failedReads(reads []string, partial bool) []failedStep {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := []failedStep{}
	if partial {
		for _, steps := range s.failed {
			found = append(found, steps...)
		}
	}
	for _, read := range reads {
		head, _, _ := strings.Cut(read, ".")
		found = append(found, s.failed[head]...)
	}
	slices.SortFunc(found, func(x, y failedStep) int { return strings.Compare(x.path, y.path) })
	return slices.Compact(found)
}

func (s *scope) snapshot() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.values)
}

func (s *scope) readsUntrusted(reads []string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, read := range reads {
		head, _, _ := strings.Cut(read, ".")
		if s.untrusted[head] {
			return true
		}
	}
	return false
}

// lookup follows a dotted context path such as order.id.
func (s *scope) lookup(path string) (any, bool) {
	var current any = s.snapshot()
	for part := range strings.SplitSeq(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[part]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

const nanosPerUnit = 1e9

// tally sums a run's cost. Money is summed in whole nano-units, so 0.0004 and 0.0031 add up to exactly 0.0035.
type tally struct {
	nanos     int64
	currency  string
	tokensIn  int
	tokensOut int
	used      bool
}

// add counts a cost and tells whether its money fitted the run total's currency.
func (t *tally) add(cost *events.Cost) bool {
	if cost == nil {
		return true
	}
	t.used = true
	t.tokensIn += cost.TokensIn
	t.tokensOut += cost.TokensOut
	if cost.Money == nil {
		return true
	}
	if t.currency != "" && t.currency != cost.Money.Currency {
		return false
	}
	t.currency = cost.Money.Currency
	t.nanos += int64(math.Round(cost.Money.Amount * nanosPerUnit))
	return true
}

func (t *tally) total() *events.Cost {
	if !t.used {
		return nil
	}
	total := &events.Cost{TokensIn: t.tokensIn, TokensOut: t.tokensOut}
	if t.currency != "" {
		total.Money = &plan.Money{Amount: float64(t.nanos) / nanosPerUnit, Currency: t.currency}
	}
	return total
}
