package syncs_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/spend"
)

type withMeaning struct{ *fake.Driver }

func (m withMeaning) Declare() wire.Declaration {
	declared := m.Driver.Declare()
	declared.Abilities.Meaning = true
	return declared
}

const rate = 0.001

func priced(s *syncs.Service, model string, calls *int) {
	cost := func(tokens int) *events.Cost {
		return &events.Cost{TokensIn: tokens, Money: &plan.Money{Amount: float64(tokens) * rate, Currency: usd}}
	}
	s.Driver = withMeaning{fake.New()}
	s.Pricing = func(*plan.Step) *knowledge.Pricing {
		return &knowledge.Pricing{Model: model, Dimensions: 2, Cost: cost}
	}
	s.Embed = func(*plan.Step) knowledge.Embedder {
		return func(_ context.Context, texts []string) ([][]float64, *events.Cost, error) {
			*calls++
			vectors := make([][]float64, len(texts))
			for i := range texts {
				vectors[i] = []float64{1, 0}
			}
			return vectors, cost(len(texts) * 10), nil
		}
	}
}

func monthOf(t *testing.T, book store.Spend) store.MonthTotal {
	t.Helper()
	total, err := book.Month(syncs.AgentOf(policiesName), store.MonthOf(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	return total
}

func TestAC7AC52AScheduledSyncOverTheMonthBudgetEmbedsNothingAndSaysWhatWaitsAndWhy(t *testing.T) {
	var logs bytes.Buffer
	s, calls := service(&logs), 0
	priced(s, "small", &calls)
	book := spend.NewMemory()
	s.Spend = book
	tight := syncs.Payer{Agent: triageAgent, Month: &plan.Envelope{Money: &plan.Money{Amount: 0.001, Currency: usd}}}
	done, err := s.Scheduled(t.Context(), policiesName, tight)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 0 || done.Applied.Embedded != 0 || done.Applied.OverBudget == 0 || done.Applied.Documents != 1 {
		t.Fatalf("an over-budget scheduled sync did %+v with %d calls", done.Applied, calls)
	}
	saysWhatWaits(t, logs.String())
	if total := monthOf(t, book); total.Cost != nil && total.Cost.Money != nil && total.Cost.Money.Amount > 0 {
		t.Fatalf("a refused reservation was spent: %+v", total.Cost)
	}
}

func saysWhatWaits(t *testing.T, line string) {
	t.Helper()
	if !strings.Contains(line, `"overBudget":`) || !strings.Contains(line, knowledge.ErrOverBudget.Error()) ||
		!strings.Contains(line, `"trigger":"schedule"`) {
		t.Fatalf("the audit does not say what waits and why: %s", line)
	}
}

func TestAC7AScheduledSyncWithinBudgetEmbedsTheNewAndSettlesItAndAModelChangeNeverReReadsAll(t *testing.T) {
	var logs bytes.Buffer
	s, calls := service(&logs), 0
	priced(s, "small", &calls)
	book := spend.NewMemory()
	s.Spend = book
	payer := syncs.Payer{Agent: triageAgent, Month: &plan.Envelope{Money: &plan.Money{Amount: 10, Currency: usd}}}
	done, err := s.Scheduled(t.Context(), policiesName, payer)
	if err != nil || calls != 1 || done.Applied.Embedded == 0 || done.Applied.OverBudget != 0 {
		t.Fatalf("a scheduled sync within budget did %+v, %d calls, %v", done.Applied, calls, err)
	}
	countedInTheMonth(t, book)
	driver := s.Driver
	priced(s, "large", &calls)
	s.Driver = driver
	again, err := s.Scheduled(t.Context(), policiesName, payer)
	if err != nil || calls != 1 || again.Applied.Embedded != 0 || again.Report.Unchanged != 1 {
		t.Fatalf("a changed model on the schedule re-read %+v, %d calls, %v", again, calls, err)
	}
}

func TestAScheduledSyncWithNoSpendRecordEmbedsNothingAndOneSyncOfASetRunsAtATime(t *testing.T) {
	s, calls := service(&bytes.Buffer{}), 0
	priced(s, "small", &calls)
	done, err := s.Scheduled(t.Context(), policiesName, syncs.Payer{Agent: triageAgent})
	if err != nil || calls != 0 || done.Applied.Waiting == 0 {
		t.Fatalf("with no spend record a scheduled sync did %+v, %d calls, %v", done.Applied, calls, err)
	}
	if s.Running(policiesName) {
		t.Fatal("a finished sync still runs")
	}
	if _, err := s.Scheduled(t.Context(), "other", syncs.Payer{}); err == nil {
		t.Fatal("a scheduled sync of an unknown set ran")
	}
}

func countedInTheMonth(t *testing.T, book store.Spend) {
	t.Helper()
	if total := monthOf(t, book); total.Cost == nil || total.Cost.Money == nil || total.Cost.Money.Amount <= 0 {
		t.Fatalf("the embedding was not counted in the month: %+v", total)
	}
}
