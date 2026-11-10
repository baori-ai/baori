package ledger_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const eur = "EUR"

func money(amount float64) *events.Cost {
	return &events.Cost{Money: &plan.Money{Amount: amount, Currency: eur}}
}

func runOf(amount float64) ledger.Limit {
	envelope := &plan.Envelope{Money: &plan.Money{Amount: amount, Currency: eur}}
	return ledger.Limit{Name: ledger.EnvelopeRun, Envelope: envelope}
}

// Proves AC-2.
func TestAC2ManyCallsAtOnceNeverHoldMoreThanTheEnvelope(t *testing.T) {
	l := ledger.New(nil, runOf(1))
	var wg sync.WaitGroup
	var mu sync.Mutex
	passed := 0
	for i := range 20 {
		wg.Go(func() {
			if l.Reserve(fmt.Sprintf("c%d", i), "s", money(0.3), nil) == nil {
				mu.Lock()
				passed++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if passed != 3 || l.Open() != 3 {
		t.Fatalf("%d calls passed, %d open, want 3", passed, l.Open())
	}
}

// Proves AC-3.
func TestAC3AReservationExactlyEqualToTheRemainderPassesAndOneCentMoreIsRefused(t *testing.T) {
	l := ledger.New(nil, runOf(1))
	l.Count("before", money(0.4))
	if refusal := l.Reserve("over", "s", money(0.61), nil); refusal == nil || refusal.Reached {
		t.Fatalf("one cent over passed: %+v", refusal)
	}
	if refusal := l.Reserve("exact", "s", money(0.6), nil); refusal != nil {
		t.Fatalf("the exact remainder was refused: %+v", refusal)
	}
}

// Proves AC-5.
func TestAC5ASettledCallStaysHeldUntilItsStepLands(t *testing.T) {
	l := ledger.New(nil, runOf(1))
	l.Reserve("c1", "s", money(0.9), nil)
	l.Settle("c1", money(0.2), false)
	l.Settle("c1", money(0.5), false)
	if l.Open() != 0 || l.Reserve("c2", "t", money(0.81), nil) == nil {
		t.Fatal("the settled cost did not stay held")
	}
	l.Count("s", money(0.2))
	if spent := l.Spent(); spent.Money.Amount != 0.2 || l.Reserve("c3", "t", money(0.8), nil) != nil {
		t.Fatalf("the landed step counts %+v", spent)
	}
}

// Proves AC-6.
func TestAC6AReleasedReservationLeavesTheBudgetAsBefore(t *testing.T) {
	l := ledger.New(nil, runOf(1))
	l.Reserve("c1", "s", money(1), nil)
	l.Settle("c1", nil, false)
	l.Settle("unknown", money(1), true)
	if l.Open() != 0 || l.Spent() != nil || l.Reserve("c2", "s", money(1), nil) != nil {
		t.Fatal("the released reservation still holds the budget")
	}
}

func TestAStepsOwnEnvelopeCountsOnlyItsOwnCalls(t *testing.T) {
	l := ledger.New(nil)
	own := &plan.Envelope{Tokens: 100}
	l.Reserve("other", "t", &events.Cost{TokensIn: 90}, nil)
	if l.Reserve("c1", "s", &events.Cost{TokensIn: 60}, own) != nil {
		t.Fatal("another step's hold counted in this step's envelope")
	}
	refusal := l.Reserve("c2", "s", &events.Cost{TokensIn: 60}, own)
	if refusal == nil || refusal.Envelope != ledger.EnvelopeStep || refusal.Field != ledger.FieldTokens {
		t.Fatalf("refusal %+v", refusal)
	}
	if sentence := refusal.Sentence("s", "it fails"); !strings.Contains(sentence, "step s has 40 left of its 100 "+
		"token budget, and step s could cost up to 60 tokens") {
		t.Fatalf("the sentence is %q", sentence)
	}
}

func TestAReachedEnvelopeSaysWhatWasSpent(t *testing.T) {
	l := ledger.New(nil, ledger.Limit{Name: ledger.EnvelopeRun, Envelope: &plan.Envelope{Tokens: 10}},
		ledger.Limit{Name: ledger.EnvelopeMonth})
	l.Count("before", &events.Cost{TokensIn: 6, TokensOut: 4})
	refusal := l.Reserve("c", "s", &events.Cost{TokensIn: 1}, nil)
	if refusal == nil || !refusal.Reached || refusal.Field != ledger.FieldTokens {
		t.Fatalf("refusal %+v", refusal)
	}
	if sentence := refusal.Sentence("s", "the run ends"); sentence != "the run has used 10 of its 10 token budget, "+
		"so step s was not sent to a model and the run ends" {
		t.Fatalf("the sentence is %q", sentence)
	}
}

func TestAMoneyRefusalSaysWhatIsLeftAndWhatTheCallCouldCost(t *testing.T) {
	l := ledger.New(nil, runOf(1))
	refusal := l.Reserve("c", "s", money(1.5), nil)
	if sentence := refusal.Sentence("s", "it fails"); sentence != "the run has 1 EUR left of its 1 EUR budget, "+
		"and step s could cost up to 1.5 EUR, so it was not sent to a model and it fails" {
		t.Fatalf("the sentence is %q", sentence)
	}
}

// month refuses everything past its one allowed call and records what was settled.
type month struct {
	allowed int
	settled []string
}

func (m *month) Reserve(_, _ string, worst *events.Cost) *ledger.Refusal {
	if m.allowed == 0 {
		return &ledger.Refusal{
			Envelope: ledger.EnvelopeMonth, Reached: true, Total: &events.Cost{TokensIn: 1}, Worst: worst,
			Limit: &plan.Envelope{Tokens: 1}, Field: ledger.FieldTokens,
		}
	}
	m.allowed--
	return nil
}

func (m *month) Settle(call string, _ *events.Cost, _ bool) {
	m.settled = append(m.settled, call)
}

func TestTheMonthIsAskedAfterTheRunAndSettlesEveryCall(t *testing.T) {
	m := &month{allowed: 1}
	l := ledger.New(m, runOf(10))
	if l.Reserve("c1", "s", money(1), nil) != nil {
		t.Fatal("the first call was refused")
	}
	refusal := l.Reserve("c2", "s", money(1), nil)
	if refusal == nil || refusal.Envelope != ledger.EnvelopeMonth || l.Open() != 1 {
		t.Fatalf("refusal %+v, open %d", refusal, l.Open())
	}
	if !strings.HasPrefix(refusal.Sentence("s", "x"), "the agent's month has used") {
		t.Fatalf("the sentence is %q", refusal.Sentence("s", "x"))
	}
	l.Settle("c1", money(0.5), false)
	if len(m.settled) != 1 || m.settled[0] != "c1" {
		t.Fatalf("the month settled %v", m.settled)
	}
}

func TestACostInAnotherCurrencyIsReportedAsNotFitting(t *testing.T) {
	l := ledger.New(nil)
	l.Count("a", money(1))
	if l.Count("b", &events.Cost{Money: &plan.Money{Amount: 1, Currency: "USD"}}) {
		t.Fatal("a second currency fitted")
	}
}

func TestTrimKeepsFourSignificantDigits(t *testing.T) {
	if ledger.Trim(1.23456) != "1.235" {
		t.Fatal(ledger.Trim(1.23456))
	}
}

// Proves AC-26.
func TestAC26CacheTokensCountAgainstATokenEnvelopeAndStayInTheRunTotal(t *testing.T) {
	l := ledger.New(nil, ledger.Limit{Name: ledger.EnvelopeRun, Envelope: &plan.Envelope{Tokens: 10}})
	l.Count("before", &events.Cost{TokensIn: 2, CacheWriteTokens: 3, CacheReadTokens: 5})
	refusal := l.Reserve("c", "s", &events.Cost{TokensIn: 1}, nil)
	if refusal == nil || !refusal.Reached || refusal.Field != ledger.FieldTokens {
		t.Fatalf("refusal %+v, want the token budget reached by 2 in and 8 cache tokens", refusal)
	}
	if spent := l.Spent(); spent.CacheWriteTokens != 3 || spent.CacheReadTokens != 5 {
		t.Errorf("the run total %+v left out the cache tokens", spent)
	}
}
