package runsearch_test

import (
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runsearch"
)

const agentName = "refund"

func TestAC22EveryFilterIsABoundParameterAndTheCursorIsKeyset(t *testing.T) {
	at := time.Unix(100, 0)
	cursor := store.CursorOf(store.RunRow{Created: at, Order: 7})
	query, args, err := runsearch.Search(store.RunQuery{
		Agent: "refund'; DROP TABLE runs; --", Status: "failed", Code: "x", From: at, To: at,
		Agents: []string{agentName, "triage"}, Cursor: cursor, Limit: 500,
	}, `''`)
	if err != nil || strings.Contains(query, "DROP") || len(args) != 11 || args[len(args)-1] != store.PageSize+1 {
		t.Fatalf("query %s args %v (%v)", query, args, err)
	}
	if !strings.Contains(query, "ORDER BY created DESC, ord DESC") || !strings.Contains(query, "agent IN (?, ?)") {
		t.Fatalf("query %s", query)
	}
}

func TestAC23AForgedCursorAndTheCodesListAreChecked(t *testing.T) {
	if _, _, err := runsearch.Search(store.RunQuery{Cursor: "not-a-cursor"}, `''`); err == nil {
		t.Fatal("a forged cursor was accepted")
	}
	codes, codeArgs := runsearch.Codes([]string{agentName})
	if !strings.Contains(codes, "agent IN (?)") || len(codeArgs) != 1 {
		t.Fatalf("codes %s %v", codes, codeArgs)
	}
	if len(runsearch.Down()) != 14 || len(runsearch.Steps("INTEGER", "REAL")) != 14 {
		t.Fatal("version 6 and its way down must match")
	}
}

func TestAC22EachEventChangesOnlyItsOwnColumns(t *testing.T) {
	cases := map[string]struct {
		event store.Event
		count int
	}{
		"started":   {store.Event{Type: events.TypeRunStarted, Agent: agentName}, 1},
		"completed": {store.Event{Type: events.TypeRunFinished, Outcome: events.OutcomeCompleted}, 2},
		"error":     {store.Event{Type: events.TypeRunError, Code: "x"}, 2},
		"attempt":   {store.Event{Type: events.TypeCustom, Name: events.NameModelAttempt, Value: map[string]any{}}, 1},
		"step":      {store.Event{Type: events.TypeStepStarted}, 0},
	}
	for name, c := range cases {
		if got := runsearch.Changes("r1", c.event); len(got) != c.count {
			t.Errorf("%s made %d changes, want %d", name, len(got), c.count)
		}
	}
	fill := runsearch.Fill(store.RunRow{ID: "r1", Finished: time.Unix(5, 0), Cost: store.RunCost{Currency: "EUR"}})
	if len(fill.Args) != 9 || fill.Args[2] != time.Unix(5, 0).UnixNano() {
		t.Fatalf("fill %v", fill.Args)
	}
}
