package learning_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const refund = "refund"

// @obligation AC-6
// TestSettingsReadAllOrNamedAgents reads learning.json's agents as "all" or a list, and refuses anything else.
func TestSettingsReadAllOrNamedAgents(t *testing.T) {
	for _, c := range []struct {
		json string
		want learning.AgentList
	}{{`"all"`, learning.AgentList{All: true}}, {`["refund"]`, learning.AgentList{Names: []string{refund}}}} {
		var settings learning.Settings
		if err := json.Unmarshal([]byte(`{"format":1,"agents":`+c.json+`,"tickets":null}`), &settings); err != nil {
			t.Fatal(err)
		}
		if settings.Agents.All != c.want.All || len(settings.Agents.Names) != len(c.want.Names) ||
			settings.Tickets != nil {
			t.Errorf("%s read as %+v", c.json, settings.Agents)
		}
		back, err := json.Marshal(settings.Agents)
		if err != nil || string(back) != c.json {
			t.Errorf("%s wrote back as %s (%v)", c.json, back, err)
		}
	}
	var bad learning.AgentList
	if err := json.Unmarshal([]byte(`"some"`), &bad); err == nil {
		t.Error("agents of \"some\" were read")
	}
	if none, _ := json.Marshal(learning.AgentList{}); string(none) != `[]` {
		t.Errorf("no agents wrote %s", none)
	}
}

// @obligation AC-6
// TestRunsAreReadThroughTheStoreOnly reads finished runs, one run and the codes through store.Store alone.
func TestRunsAreReadThroughTheStoreOnly(t *testing.T) {
	s := memory.New()
	created := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	run := store.Run{ID: "run_1", Agent: refund, Status: store.RunCompleted, Created: created}
	if err := s.CreateRun(run); err != nil {
		t.Fatal(err)
	}
	started := store.Event{Type: "RUN_STARTED", Agent: refund, Timestamp: events.Stamp{Time: created}}
	if _, err := s.AppendEvent("run_1", started); err != nil {
		t.Fatal(err)
	}
	runs := learning.StoreRuns{Store: s}
	ctx := context.Background()
	page, err := runs.Finished(ctx, refund, created.Add(-time.Hour), "")
	if err != nil || len(page.Runs) != 1 {
		t.Errorf("the scan page held %+v (%v)", page.Runs, err)
	}
	if run, _, err := runs.Load(ctx, "run_1"); err != nil || run.ID != "run_1" {
		t.Errorf("loading gave %+v (%v)", run, err)
	}
	if _, err := runs.Codes(ctx, []string{refund}); err != nil {
		t.Errorf("the codes gave %v", err)
	}
	if learning.RunPage != 100 || learning.MaxBudgetShare != 0.1 {
		t.Error("the page or the budget share bound moved")
	}
}
