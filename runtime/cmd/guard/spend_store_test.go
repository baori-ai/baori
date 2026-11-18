package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/spendtable"
)

func TestAC69AGuardOnADurableStoreKeepsItsMonthSpendInTheRunDatabaseAndWritesNoSpendFile(t *testing.T) {
	record := filepath.Join(t.TempDir(), "spend.jsonl")
	s := modelsServing(t, map[string]string{keyName: sentinelKey}, "--models-live", "--spend="+record)
	live, err := liveModels(s, anthropicTable("anthropic"))
	if err != nil {
		t.Fatal(err)
	}
	opened, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = opened.Close() }()
	s.kept = &kept{Store: opened, kind: embedded.Name, name: opened.Path(), months: opened}
	spend, err := spendOf(s, live)
	if _, inTables := spend.(*spendtable.Table); err != nil || !inTables {
		t.Fatalf("the month spend is %T (%v)", spend, err)
	}
	if err := spend.Append(store.SpendEntry{Kind: store.SpendStep, Agent: "refund", Month: "2026-11"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(record); !os.IsNotExist(err) {
		t.Fatalf("a guard on a durable store wrote the spend file (%v)", err)
	}
}

type brokenMonths struct{}

func (brokenMonths) MonthSpend(context.Context, time.Time) (*spendtable.Table, error) {
	return nil, os.ErrPermission
}

func TestAC69AMonthSpendThatCannotBeOpenedStopsTheGuardNamingTheStore(t *testing.T) {
	s := modelsServing(t, map[string]string{keyName: sentinelKey}, "--models-live")
	live, _ := liveModels(s, anthropicTable("anthropic"))
	s.kept = &kept{kind: embedded.Name, name: "storage/baori.db", months: brokenMonths{}}
	if _, err := spendOf(s, live); err == nil || !strings.Contains(err.Error(), "storage/baori.db") {
		t.Fatalf("the error is %v", err)
	}
}
