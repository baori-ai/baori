package conformance

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

const (
	cheap      = "cheap"
	shaper     = "anthropic"
	shapedText = "Digital goods: refund within 14 days, store credit after."
)

// shapingCaller answers every shaping call with one short text and counts the calls.
type shapingCaller struct{ calls int }

func (c *shapingCaller) Call(context.Context, models.Request) models.Answer {
	c.calls++
	return models.Answer{
		Outcome: models.OutcomeAnswered, Output: map[string]any{"text": shapedText}, TokensIn: 300, TokensOut: 20,
	}
}

// shapingMeter holds every reservation and settles it, as the run's budget does for an AI step.
type shapingMeter struct{ reserved, settled int }

func (m *shapingMeter) Reserve(string, *events.Cost) *ledger.Refusal {
	m.reserved++
	return nil
}

func (m *shapingMeter) Settle(string, *events.Cost, bool) { m.settled++ }

func shapingSet() *plan.Step {
	set := setOf()
	set.ModelShaping, set.ShapingModels = true, cheap
	return set
}

func shapingOf(caller models.Caller) *knowledgestep.Shaping {
	return &knowledgestep.Shaping{
		Table: &models.Table{Models: map[string][]models.Entry{cheap: {{
			Driver: shaper, Connection: shaper, Model: "claude-haiku",
			Price: models.Price{In: 1, Out: 5, Currency: "EUR"},
		}}}},
		Callers: map[string]models.Caller{shaper: caller},
	}
}

// shapedByModel runs guard check 15 with model shaping on: one budgeted, metered model call on the chosen passages,
// an output in budget marked shaped and untrusted that lists its sources, and the chosen passages in the run record.
// In fakes mode the guard has no shaping models, so the same set gives the passages and calls no model.
func shapedByModel(t suite.T, fresh func() wire.Driver) {
	t.Helper()
	caller, meter := &shapingCaller{}, &shapingMeter{}
	s := storeOf(fresh(), folderOf())
	s.Shaping = shapingOf(caller)
	outcome, err := knowledgestep.Run(context.Background(), s, knowledgestep.Line{
		Step: shapingSet(), Question: question, Meter: meter,
	})
	if err != nil {
		t.Fatal(err)
	}
	if caller.calls != 1 || meter.reserved != 1 || meter.settled != 1 {
		t.Fatalf("shaping made %d calls, %d reserved, %d settled", caller.calls, meter.reserved, meter.settled)
	}
	shapedInBudget(t, outcome)
	fakes := searchedWith(t, storeOf(fresh(), folderOf()), shapingSet())
	if len(passagesOf(t, fakes)) == 0 || fakes.Value["shaping"] != nil || fakes.Chosen != nil {
		t.Fatalf("shaping in fakes mode gave %v", fakes.Value)
	}
}

func shapedInBudget(t suite.T, outcome knowledgestep.Outcome) {
	t.Helper()
	shaped := shapedOf(t, outcome)
	data, _ := json.Marshal(outcome.Output)
	if !shaped.Shaped || !shaped.Untrusted || shaped.Text != shapedText || len(shaped.Sources) == 0 ||
		len(data) > knowledge.DefaultMaxKb*1024 || len(outcome.Chosen) != len(shaped.Sources) {
		t.Fatalf("shaping on gave %+v and kept %d passages", shaped, len(outcome.Chosen))
	}
	about, _ := outcome.Value["shaping"].(map[string]any)
	value, _ := json.Marshal(outcome.Value)
	if about["shaped"] != true || about["cost"] == nil || containsText(string(value)) {
		t.Fatalf("knowledge.searched says %s", value)
	}
}

func searchedWith(t suite.T, s *knowledgestep.Store, set *plan.Step) knowledgestep.Outcome {
	t.Helper()
	outcome, err := knowledgestep.Run(context.Background(), s, knowledgestep.Line{
		Step: set, Question: question, Meter: &shapingMeter{},
	})
	if err != nil {
		t.Fatal(err)
	}
	return outcome
}

func shapedOf(t suite.T, outcome knowledgestep.Outcome) knowledgestep.Shaped {
	t.Helper()
	if len(outcome.Output) != 1 {
		t.Fatalf("a shaped search gave %d results", len(outcome.Output))
	}
	data, _ := json.Marshal(outcome.Output[0])
	var shaped knowledgestep.Shaped
	if err := json.Unmarshal(data, &shaped); err != nil {
		t.Fatal(err)
	}
	return shaped
}

func containsText(value string) bool {
	return len(value) == 0 || strings.Contains(value, shapedText) || strings.Contains(value, question)
}
