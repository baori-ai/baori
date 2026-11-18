package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/storetest"
)

func TestAC65TwoHundredParallelReservationsNeverOverspendOneMonthBudgetOnPostgres(t *testing.T) {
	s := open(t, schemaIn(t, server(t)))
	defer func() { _ = s.Close() }()
	table, err := s.MonthSpend(context.Background(), time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	storetest.MonthSpendRace(t, table)
}

func TestAC66ARepeatedSettleOrReleaseCountsOnceInTheMonthOfItsReservationOnPostgres(t *testing.T) {
	s := open(t, schemaIn(t, server(t)))
	defer func() { _ = s.Close() }()
	table, err := s.MonthSpend(context.Background(), time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	storetest.MonthSpendSettlesOnce(t, table)
}
