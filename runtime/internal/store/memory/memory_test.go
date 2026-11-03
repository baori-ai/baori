package memory_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func withRun(t *testing.T, id string) *memory.Store {
	t.Helper()
	m := memory.New()
	if err := m.CreateRun(store.Run{ID: id, Status: store.RunRunning}); err != nil {
		t.Fatalf("create run: %v", err)
	}
	return m
}

func TestEventsAreNumberedPerRunFromOne(t *testing.T) {
	m := withRun(t, "a")
	if err := m.CreateRun(store.Run{ID: "b"}); err != nil {
		t.Fatalf("create run: %v", err)
	}
	cases := []struct {
		name string
		run  string
		want int
	}{
		{"first in a", "a", 1},
		{"second in a", "a", 2},
		{"first in b", "b", 1},
		{"third in a", "a", 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := m.AppendEvent(tc.run, events.Event{Type: events.TypeCustom})
			if err != nil {
				t.Fatalf("append: %v", err)
			}
			if got != tc.want {
				t.Errorf("got seq %d, want %d", got, tc.want)
			}
		})
	}
}

func TestEventsFromIsInclusiveAndBeyondTheEndIsEmpty(t *testing.T) {
	m := withRun(t, "a")
	for range 3 {
		if _, err := m.AppendEvent("a", events.Event{Type: events.TypeCustom}); err != nil {
			t.Fatalf("append: %v", err)
		}
	}
	cases := []struct {
		name string
		from int
		want int
	}{
		{"zero is all", 0, 3},
		{"one is all", 1, 3},
		{"two skips one", 2, 2},
		{"last", 3, 1},
		{"beyond", 9, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := m.Events("a", tc.from)
			if err != nil {
				t.Fatalf("events: %v", err)
			}
			if len(got) != tc.want {
				t.Errorf("got %d events, want %d", len(got), tc.want)
			}
		})
	}
}

func TestAnUnknownRunIsReportedAsNotFound(t *testing.T) {
	m := memory.New()
	_, _, loadErr := m.LoadRun("x")
	_, appendErr := m.AppendEvent("x", events.Event{})
	_, eventsErr := m.Events("x", 0)
	cases := []struct {
		name string
		err  error
	}{
		{"load", loadErr},
		{"append", appendErr},
		{"events", eventsErr},
		{"update", m.UpdateRun(store.Run{ID: "x"})},
		{"save step", m.SaveStep("x", "a", store.StepResult{})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !errors.Is(tc.err, store.ErrNotFound) {
				t.Errorf("got %v, want ErrNotFound", tc.err)
			}
		})
	}
}

func TestCreatingARunTwiceIsRefused(t *testing.T) {
	m := withRun(t, "a")
	if err := m.CreateRun(store.Run{ID: "a"}); !errors.Is(err, store.ErrExists) {
		t.Errorf("got %v, want ErrExists", err)
	}
}

func TestLoadRunReturnsCopies(t *testing.T) {
	m := memory.New()
	input := map[string]any{"list": []any{map[string]any{"a": 1}}}
	if err := m.CreateRun(store.Run{ID: "a", Input: input}); err != nil {
		t.Fatalf("create: %v", err)
	}
	step := store.StepResult{
		Output:   map[string]any{"b": 1},
		Binding:  &store.Binding{Input: map[string]any{"c": 1}},
		Answered: &store.Approval{Shows: map[string]any{"d": 1}},
	}
	if err := m.SaveStep("a", "s", step); err != nil {
		t.Fatalf("save: %v", err)
	}
	run, steps, err := m.LoadRun("a")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	run.Input.(map[string]any)["list"].([]any)[0].(map[string]any)["a"] = 2
	steps[0].Output.(map[string]any)["b"] = 2
	steps[0].Binding.Input["c"] = 2
	steps[0].Answered.Shows["d"] = 2
	run, steps, err = m.LoadRun("a")
	if err != nil {
		t.Fatalf("load again: %v", err)
	}
	if got := run.Input.(map[string]any)["list"].([]any)[0].(map[string]any)["a"]; got != 1 {
		t.Errorf("run input: got %v, want 1", got)
	}
	if got := steps[0].Output.(map[string]any)["b"]; got != 1 {
		t.Errorf("step output: got %v, want 1", got)
	}
	if got := steps[0].Binding.Input["c"]; got != 1 {
		t.Errorf("binding input: got %v, want 1", got)
	}
	if got := steps[0].Answered.Shows["d"]; got != 1 {
		t.Errorf("answered approval: got %v, want 1", got)
	}
}

func TestSavingAStepAgainReplacesIt(t *testing.T) {
	m := withRun(t, "a")
	for _, status := range []string{events.StatusWaiting, events.StatusDone} {
		if err := m.SaveStep("a", "s", store.StepResult{Status: status}); err != nil {
			t.Fatalf("save: %v", err)
		}
	}
	_, steps, err := m.LoadRun("a")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(steps) != 1 || steps[0].Status != events.StatusDone || steps[0].Path != "s" {
		t.Errorf("got %+v, want one done step at s", steps)
	}
}

func TestRunsFilterByStatus(t *testing.T) {
	m := withRun(t, "a")
	if err := m.CreateRun(store.Run{ID: "b", Status: store.RunRunning}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := m.UpdateRun(store.Run{ID: "b", Status: store.RunParked}); err != nil {
		t.Fatalf("update: %v", err)
	}
	cases := []struct {
		name   string
		status string
		want   int
	}{
		{"all", "", 2},
		{"parked", store.RunParked, 1},
		{"none", store.RunFailed, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := m.Runs(tc.status)
			if err != nil {
				t.Fatalf("runs: %v", err)
			}
			if len(got) != tc.want {
				t.Errorf("got %d runs, want %d", len(got), tc.want)
			}
		})
	}
}

func TestOutboxKeepsMessagesInOrder(t *testing.T) {
	m := memory.New()
	for _, channel := range []string{"email", "slack"} {
		if err := m.SaveOutbox(store.Message{Channel: channel}); err != nil {
			t.Fatalf("save: %v", err)
		}
	}
	got, err := m.Outbox()
	if err != nil {
		t.Fatalf("outbox: %v", err)
	}
	if len(got) != 2 || got[0].Channel != "email" || got[1].Channel != "slack" {
		t.Errorf("got %+v, want email then slack", got)
	}
}
