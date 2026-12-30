package conformance

import (
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

const euro = "EUR"

func search(t suite.T, h Harness) {
	t.Helper()
	t.Run("40 AC-22 runs are found by error code, agent, status and time, each with its summed cost", func(t suite.T) {
		searched(t, fresh(t, h))
	})
	t.Run("41 AC-23 the time bounds are included, an unknown code finds none and paging gives each run once",
		func(t suite.T) { pagedRuns(t, fresh(t, h)) })
	t.Run("42 AC-25 AC-26 a usage written twice is counted once, and a run with no model costs zero",
		func(t suite.T) { countedOnce(t, fresh(t, h)) })
	t.Run("43 AC-24 a run is found by its agent once it is created, before any event, with the same row unfiltered",
		func(t suite.T) { foundOnceCreated(t, fresh(t, h)) })
	t.Run("44 AC-26 a found run says who started it",
		func(t suite.T) { saysWhoStarted(t, fresh(t, h)) })
}

func saysWhoStarted(t suite.T, s store.Store) {
	t.Helper()
	named, nobody := runOf("named", noon()), runOf("nobody", noon().Add(time.Second))
	nobody.Actor = events.Actor{}
	if err := errors.Join(s.CreateRun(named), s.CreateRun(nobody)); err != nil {
		t.Fatal(err)
	}
	page, err := s.SearchRuns(store.RunQuery{})
	if err != nil || len(page.Runs) != 2 {
		t.Fatalf("found %+v (%v), want both runs", page, err)
	}
	if page.Runs[1].Actor != named.Actor || page.Runs[0].Actor != nobody.Actor {
		t.Errorf("the rows say %+v and %+v started them", page.Runs[1].Actor, page.Runs[0].Actor)
	}
}

// foundOnceCreated creates a run that appends no RUN_STARTED, as a knowledge sync does.
func foundOnceCreated(t suite.T, s store.Store) {
	t.Helper()
	sync := runOf("sync", noon())
	sync.Agent = "knowledge:policies"
	if err := s.CreateRun(sync); err != nil {
		t.Fatal(err)
	}
	all, err := s.SearchRuns(store.RunQuery{})
	found, foundErr := s.SearchRuns(store.RunQuery{Agent: sync.Agent})
	if err != nil || foundErr != nil || len(all.Runs) != 1 || fmt.Sprint(found) != fmt.Sprint(all) {
		t.Errorf("by agent %+v (%v), unfiltered %+v (%v), want the one run in both", found, foundErr, all, err)
	}
	if all.Filling || len(all.Runs) == 1 && all.Runs[0].Agent != sync.Agent {
		t.Errorf("a run just created reads %+v, want its agent and nothing left to fill", all)
	}
}

func attempt(amount float64, tokens int, estimate bool) store.Event {
	return store.Event{Type: events.TypeCustom, Name: events.NameModelAttempt, Value: map[string]any{
		"estimate": estimate, "cost": &events.Cost{
			Money: &plan.Money{Amount: amount, Currency: euro}, TokensIn: tokens, TokensOut: 1,
		},
	}}
}

func ended(t suite.T, s store.Store, run store.Run, code string, more ...store.Event) {
	t.Helper()
	if err := s.CreateRun(run); err != nil {
		t.Fatal(err)
	}
	stamp := events.Stamp{Time: run.Created}
	end := store.Event{Type: events.TypeRunFinished, Outcome: events.OutcomeCompleted, Timestamp: stamp}
	if code != "" {
		end = store.Event{Type: events.TypeRunError, Code: code, Timestamp: stamp}
	}
	started := store.Event{Type: events.TypeRunStarted, Agent: run.Agent, Timestamp: stamp}
	for _, event := range append(append([]store.Event{started}, more...), end) {
		if _, err := s.AppendEvent(run.ID, event); err != nil {
			t.Fatal(err)
		}
	}
	run.Status = map[bool]string{true: store.RunFailed, false: store.RunCompleted}[code != ""]
	if err := s.UpdateRun(run); err != nil {
		t.Fatal(err)
	}
}

func ids(page store.RunPage) []string {
	found := []string{}
	for _, row := range page.Runs {
		found = append(found, row.ID)
	}
	return found
}

func searched(t suite.T, s store.Store) {
	t.Helper()
	other := runOf("r2", noon().Add(time.Hour))
	other.Agent = "triage"
	ended(t, s, runOf("r1", noon()), "", attempt(0.25, 10, false), attempt(0.5, 20, false))
	ended(t, s, other, "budget-exceeded", attempt(0.1, 5, true))
	ended(t, s, runOf("r3", noon().Add(2*time.Hour)), "")
	cases := map[string]store.RunQuery{
		"r2":    {Code: "budget-exceeded"},
		"r3,r1": {Agent: agentName},
		"r3":    {Agent: agentName, From: noon().Add(time.Minute)},
		"r1":    {Status: store.RunCompleted, To: noon()},
	}
	for want, query := range cases {
		if page, err := s.SearchRuns(query); err != nil || fmt.Sprint(ids(page)) != fmt.Sprint(splitIDs(want)) {
			t.Errorf("%+v found %v (%v), want %s", query, ids(page), err, want)
		}
	}
	summed(t, s)
}

func summed(t suite.T, s store.Store) {
	t.Helper()
	page, _ := s.SearchRuns(store.RunQuery{})
	costs := map[string]store.RunCost{}
	for _, row := range page.Runs {
		costs[row.ID] = row.Cost
	}
	want := map[string]store.RunCost{
		"r1": {Amount: 0.75, Currency: euro, Tokens: 32, Called: true},
		"r2": {Amount: 0.1, Currency: euro, Tokens: 6, Called: true, Unknown: true},
		"r3": {},
	}
	if fmt.Sprint(costs) != fmt.Sprint(want) {
		t.Errorf("costs %+v, want %+v", costs, want)
	}
	codes, err := s.RunCodes(nil)
	seen := store.CodeCount{Code: "budget-exceeded", Runs: 1, Description: store.NoDescription}
	if err != nil || len(codes) != 1 || codes[0] != seen {
		t.Errorf("codes %v (%v)", codes, err)
	}
}

func splitIDs(text string) []string {
	found := []string{}
	start := 0
	for i := range len(text) + 1 {
		if i == len(text) || text[i] == ',' {
			found = append(found, text[start:i])
			start = i + 1
		}
	}
	return found
}

func pagedRuns(t suite.T, s store.Store) {
	t.Helper()
	for i := range store.PageSize + 5 {
		ended(t, s, runOf(fmt.Sprintf("p%03d", i), noon().Add(time.Duration(i%7)*time.Second)), "")
	}
	if page, _ := s.SearchRuns(store.RunQuery{Code: "no-such-code"}); len(page.Runs) != 0 {
		t.Errorf("an unknown code found %v", ids(page))
	}
	bounded, _ := s.SearchRuns(store.RunQuery{From: noon().Add(6 * time.Second), To: noon().Add(6 * time.Second)})
	seen, err := everyPage(s)
	if err != nil || len(seen) != store.PageSize+5 || len(bounded.Runs) != 15 {
		t.Errorf("paging saw %d runs (%v), the bounds %d", len(seen), err, len(bounded.Runs))
	}
	for id, times := range seen {
		if times != 1 {
			t.Errorf("%s came back %d times", id, times)
		}
	}
	if _, err := s.SearchRuns(store.RunQuery{Cursor: "forged"}); err == nil {
		t.Error("a forged cursor was read")
	}
}

func everyPage(s store.Store) (map[string]int, error) {
	seen := map[string]int{}
	page, err := s.SearchRuns(store.RunQuery{})
	for pages := 0; err == nil; pages++ {
		for _, id := range ids(page) {
			seen[id]++
		}
		if page.Next == "" || pages > 3 {
			break
		}
		page, err = s.SearchRuns(store.RunQuery{Cursor: page.Next})
	}
	return seen, err
}

func countedOnce(t suite.T, s store.Store) {
	t.Helper()
	first, again := attempt(0.25, 10, false), attempt(0.5, 20, false)
	first.Value["attempt"], again.Value["attempt"] = 1, 2
	ended(t, s, runOf("twice", noon()), "", first, again, first, again)
	ended(t, s, runOf("none", noon().Add(time.Second)), "")
	page, err := s.SearchRuns(store.RunQuery{})
	want := []any{store.RunCost{}, store.RunCost{Amount: 0.75, Currency: euro, Tokens: 32, Called: true}}
	if err != nil || len(page.Runs) != 2 || fmt.Sprint(page.Runs[0].Cost, page.Runs[1].Cost) != fmt.Sprint(want...) {
		t.Errorf("costs %+v (%v), want %+v", page.Runs, err, want)
	}
}
