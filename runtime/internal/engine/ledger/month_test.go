package ledger_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/spend"
)

func day() time.Time { return time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC) }

func monthOf(record store.Spend, limit *plan.Envelope, failed *[]error) *ledger.Spend {
	return &ledger.Spend{
		Store: record, Agent: "demo", Run: "r1", Limit: limit, Now: day,
		Failed: func(err error) { *failed = append(*failed, err) },
	}
}

func TestAMonthReservationSettlesIntoTheMonthAndARefusalLeavesNoEntry(t *testing.T) {
	record := spend.NewMemory()
	var failed []error
	m := monthOf(record, &plan.Envelope{Money: &plan.Money{Amount: 1, Currency: eur}}, &failed)
	if m.Reserve("c1", "s", money(0.8)) != nil {
		t.Fatal("a fitting call was refused")
	}
	if refusal := m.Reserve("c2", "s", money(0.3)); refusal == nil || refusal.Envelope != ledger.EnvelopeMonth {
		t.Fatalf("refusal %+v", refusal)
	}
	m.Settle("c1", money(0.5), false)
	m.Settle("c2", nil, false)
	total, _ := record.Month("demo", "2026-11")
	if total.Cost.Money.Amount != 0.5 || len(failed) != 0 {
		t.Fatalf("the month holds %+v, failed %v", total.Cost.Money, failed)
	}
}

func TestTheMonthCountsStepsAndTimeAndRefusesAtTheirLimits(t *testing.T) {
	record := spend.NewMemory()
	var failed []error
	m := monthOf(record, &plan.Envelope{Steps: 2, Time: plan.Duration{Value: time.Minute, Text: "1m"}}, &failed)
	m.Started("a")
	m.Ran(30 * time.Second)
	if m.Refused(0, 0) != nil {
		t.Fatal("a month under its limits refused the run")
	}
	if refusal := m.Refused(0, 30*time.Second); refusal == nil || refusal.Field != ledger.FieldTime {
		t.Fatalf("refusal %+v", refusal)
	}
	m.Started("b")
	if refusal := m.Refused(0, 0); refusal == nil || refusal.Field != ledger.FieldSteps ||
		!strings.Contains(refusal.Used, "taken 2 of its 2 steps") {
		t.Fatalf("refusal %+v", refusal)
	}
}

func TestAMonthWhoseMoneyIsSpentRefusesTheRun(t *testing.T) {
	record := spend.NewMemory()
	var failed []error
	m := monthOf(record, &plan.Envelope{Tokens: 5}, &failed)
	m.Reserve("c", "s", &events.Cost{TokensIn: 5})
	if refusal := m.Refused(0, 0); refusal == nil || refusal.Field != ledger.FieldTokens || !refusal.Reached {
		t.Fatalf("refusal %+v", refusal)
	}
}

// broken is a spend record that cannot be read or written.
type broken struct{}

var errBroken = errors.New("the disk is gone")

func (broken) Reserve(store.SpendEntry, func(store.MonthTotal) bool) (store.MonthTotal, bool, error) {
	return store.MonthTotal{}, false, errBroken
}

func (broken) Append(store.SpendEntry) error { return errBroken }

func (broken) Month(string, string) (store.MonthTotal, error) { return store.MonthTotal{}, errBroken }

func TestAnUnreadableMonthRefusesEveryCallAndReportsWhatItCouldNotWrite(t *testing.T) {
	var failed []error
	m := monthOf(broken{}, &plan.Envelope{Tokens: 5}, &failed)
	refusal := m.Reserve("c", "s", &events.Cost{TokensIn: 1})
	if refusal == nil || !strings.Contains(refusal.Used, "no readable spend record") || m.Refused(0, 0) == nil {
		t.Fatalf("refusal %+v", refusal)
	}
	m.Started("a")
	if len(failed) != 1 {
		t.Fatalf("failed %v", failed)
	}
	if sentence := refusal.Sentence("s", "the run ends"); !strings.HasPrefix(sentence, "the agent's month has no "+
		"readable spend record") {
		t.Fatalf("the sentence is %q", sentence)
	}
}

func TestLimitedSaysNothingWithNoEnvelope(t *testing.T) {
	if ledger.Limited(ledger.EnvelopeRun, nil, 5, time.Hour) != nil {
		t.Fatal("no envelope refused")
	}
}
