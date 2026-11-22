package embedded_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/spendtable"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
)

const refundSpender = "refund"

const spendMonth = "2026-11"

func spendNow() time.Time {
	return time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
}

func stepIn(t *testing.T, table *spendtable.Table) {
	t.Helper()
	if err := table.Append(store.SpendEntry{Kind: store.SpendStep, Agent: refundSpender, Month: spendMonth}); err != nil {
		t.Fatal(err)
	}
}

func monthSpendOf(t *testing.T, s *embedded.Store) *spendtable.Table {
	t.Helper()
	table, err := s.MonthSpend(context.Background(), spendNow())
	if err != nil {
		t.Fatalf("opening the month spend: %v", err)
	}
	return table
}

func TestAC65TwoHundredParallelReservationsNeverOverspendOneMonthBudgetOnTheEmbeddedFile(t *testing.T) {
	s := open(t, pathIn(t))
	defer func() { _ = s.Close() }()
	storetest.MonthSpendRace(t, monthSpendOf(t, s))
}

func TestAC66ARepeatedSettleOrReleaseCountsOnceInTheMonthOfItsReservationOnTheEmbeddedFile(t *testing.T) {
	s := open(t, pathIn(t))
	defer func() { _ = s.Close() }()
	storetest.MonthSpendSettlesOnce(t, monthSpendOf(t, s))
}

func TestAC65TheMonthSpendIsKeptAcrossAGuardRestart(t *testing.T) {
	path := pathIn(t)
	s := open(t, path)
	e := store.SpendEntry{Agent: refundSpender, Month: spendMonth, Call: "c1", At: spendNow()}
	if _, ok, err := monthSpendOf(t, s).Reserve(e, func(store.MonthTotal) bool { return true }); !ok || err != nil {
		t.Fatalf("reserving: %v", err)
	}
	stepIn(t, monthSpendOf(t, s))
	_ = s.Close()
	again := open(t, path)
	defer func() { _ = again.Close() }()
	total, err := monthSpendOf(t, again).Month(refundSpender, spendMonth)
	if err != nil || total.Steps != 1 {
		t.Fatalf("after the restart the month holds %+v (%v)", total, err)
	}
}

func TestAC70AStepDownFromTheMonthSpendVersionIsRefusedWhileSpendIsKept(t *testing.T) {
	ctx := context.Background()
	s := open(t, pathIn(t))
	defer func() { _ = s.Close() }()
	stepIn(t, monthSpendOf(t, s))
	for range 6 {
		if err := s.StepDown(ctx); err != nil {
			t.Fatalf("the step down past the empty learning, console, loops, front desk, controls and claims gave %v", err)
		}
	}
	err := s.StepDown(ctx)
	if !errors.Is(err, spendtable.ErrHoldsSpend) {
		t.Fatalf("the step down gave %v", err)
	}
	if found, _ := s.Version(ctx); found != s.Current()-6 {
		t.Fatalf("the refused step down left version %d", found)
	}
}
