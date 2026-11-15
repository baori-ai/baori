package store_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	stepFailed = "step-failed"
	amountKey  = "amount"
	euro       = "EUR"
)

func TestAC22ARunRowIsSummedFromItsOwnEventsOnly(t *testing.T) {
	at := events.Stamp{Time: time.Unix(50, 0)}
	attempt := func(estimate bool) store.Event {
		return store.Event{Type: events.TypeCustom, Name: events.NameModelAttempt, Value: map[string]any{
			"estimate": estimate, "cost": map[string]any{
				"money": map[string]any{amountKey: 0.5, "currency": euro}, "tokensIn": 3.0, "cacheReadTokens": 2.0,
			},
		}}
	}
	row := store.Summarise(store.Run{ID: "r", Agent: "a"}, []store.Event{
		attempt(false),
		{Type: events.TypeStepFinished, Code: stepFailed},
		attempt(true),
		{Type: events.TypeRunFinished, Outcome: events.OutcomeCompleted, Timestamp: at},
	})
	want := store.RunCost{Amount: 1, Currency: euro, Tokens: 10, Called: true, Unknown: true}
	if row.ErrorCode != "" || row.Cost != want || !row.Finished.Equal(at.Time) {
		t.Fatalf("row %+v", row)
	}
	failed := store.Summarise(store.Run{ID: "r"}, []store.Event{
		{Type: events.TypeStepFinished, Code: stepFailed}, {Type: events.TypeRunFinished, Outcome: events.OutcomeFailed},
	})
	if failed.ErrorCode != stepFailed || failed.Cost.Called {
		t.Fatalf("failed %+v", failed)
	}
}

func TestAC23TheQueryBoundsAreInclusiveAndTheCursorIsReadBackOrRefused(t *testing.T) {
	at := time.Unix(100, 0)
	row := store.RunRow{Agent: "a", Status: "failed", ErrorCode: "x", Created: at, Order: 3}
	if !(store.RunQuery{From: at, To: at, Agent: "a", Status: "failed", Code: "x"}).Matches(row) {
		t.Fatal("a run at both bounds must match")
	}
	if (store.RunQuery{Agents: []string{"b"}}).Matches(row) || (store.RunQuery{To: at.Add(-1)}).Matches(row) {
		t.Fatal("a run outside the caller's agents or the bounds matched")
	}
}

func TestAC23ACursorIsReadBackAndAForgedOneRefused(t *testing.T) {
	at := time.Unix(100, 0)
	row := store.RunRow{Created: at, Order: 3}
	created, order, err := store.ReadCursor(store.CursorOf(row))
	if err != nil || created != at.UnixNano() || order != 3 {
		t.Fatalf("cursor %d %d %v", created, order, err)
	}
	for _, bad := range []string{"!!", "bm8", "eC55"} {
		if _, _, err := store.ReadCursor(bad); err == nil {
			t.Errorf("%s was read as a cursor", bad)
		}
	}
	if (store.RunQuery{}).Size() != store.PageSize || (store.RunQuery{Limit: 5}).Size() != 5 {
		t.Fatal("the page size")
	}
}

func TestFR30TheCodesListIsMostRunsFirstAndBounded(t *testing.T) {
	counts := map[string]int{"b": 2, "a": 2, "c": 5}
	for i := range store.MostCodes {
		counts[fmt.Sprintf("z%03d", i)] = 1
	}
	codes := store.SortCodes(counts)
	if len(codes) != store.MostCodes || codes[0].Code != "c" || codes[1].Code != "a" || codes[2].Code != "b" {
		t.Fatalf("codes %v", codes[:3])
	}
}

func TestAC25AUsageWrittenTwiceIsCountedOnceAndASecondCallIsNot(t *testing.T) {
	at := events.Stamp{Time: time.Unix(60, 0)}
	usage := func(attempt int) store.Event {
		return store.Event{Type: events.TypeCustom, Name: events.NameModelAttempt, Timestamp: at, Value: map[string]any{
			"attempt": attempt, "cost": map[string]any{"money": map[string]any{amountKey: 0.5, "currency": euro}},
		}}
	}
	row := store.Summarise(store.Run{ID: "r"}, []store.Event{usage(1), usage(1), usage(2)})
	if row.Cost.Amount != 1 || !row.Cost.Called {
		t.Fatalf("cost %+v", row.Cost)
	}
	if none := store.Summarise(store.Run{ID: "r"}, nil); none.Cost != (store.RunCost{}) {
		t.Fatalf("a run with no model call costs %+v", none.Cost)
	}
}
