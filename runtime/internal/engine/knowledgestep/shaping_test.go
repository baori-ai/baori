package knowledgestep_test

import (
	"context"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/models"
)

const (
	shapingList = "cheap"
	anthropic   = "anthropic"
)

// shapingCaller answers a shaping call as told and counts the calls.
type shapingCaller struct {
	calls   int
	outcome string
	output  any
}

func (c *shapingCaller) Call(context.Context, models.Request) models.Answer {
	c.calls++
	return models.Answer{Outcome: c.outcome, Output: c.output, TokensIn: 200, TokensOut: 10}
}

func shapingStore(caller models.Caller, connection string) *knowledgestep.Store {
	return &knowledgestep.Store{Driver: fake.New(), Name: fake.Name, Folders: shop(), Shaping: &knowledgestep.Shaping{
		Table: &models.Table{Models: map[string][]models.Entry{shapingList: {{
			Driver: anthropic, Connection: anthropic, Model: "claude-haiku",
			Price: models.Price{In: 1, Out: 5, Currency: "EUR"},
		}}}},
		Callers: map[string]models.Caller{connection: caller},
	}}
}

func shapedSearch(t *testing.T, store *knowledgestep.Store, meter knowledgestep.Meter) knowledgestep.Outcome {
	t.Helper()
	set := policies()
	set.ModelShaping, set.ShapingModels = true, shapingList
	outcome, err := knowledgestep.Run(context.Background(), store, knowledgestep.Line{
		Step: set, Question: question, Meter: meter,
	})
	if err != nil {
		t.Fatal(err)
	}
	return outcome
}

func TestAC9AShapedResultStaysUntrustedListsItsSourcesAndKeepsTheChosenPassages(t *testing.T) {
	caller := &shapingCaller{outcome: models.OutcomeAnswered, output: map[string]any{"text": "Refund within 14 days."}}
	meter := &recordingMeter{}
	outcome := shapedSearch(t, shapingStore(caller, anthropic), meter)
	first, _ := outcome.Output[0].(map[string]any)
	sources, _ := first["sources"].([]any)
	if caller.calls != 1 || len(meter.reserved) != 1 || len(meter.settled) != 1 || first["shaped"] != true ||
		first["untrusted"] != true || len(sources) == 0 || len(outcome.Chosen) != len(sources) {
		t.Fatalf("shaping gave %v from %d calls", first, caller.calls)
	}
	about, _ := outcome.Value["shaping"].(map[string]any)
	if about["model"] != "anthropic:claude-haiku" || about["sources"] != len(sources) {
		t.Fatalf("knowledge.searched says %v", about)
	}
}

func TestAC9ShapingThatCannotRunOrDoesNotFitGivesThePassagesThemselves(t *testing.T) {
	long := strings.Repeat("refund ", 400)
	cases := map[string]struct {
		caller     *shapingCaller
		connection string
		meter      *recordingMeter
		calls      int
		shaping    bool
	}{
		"no budget left": {
			caller: &shapingCaller{outcome: models.OutcomeAnswered}, connection: anthropic,
			meter: &recordingMeter{full: true},
		},
		"no caller for the list": {caller: &shapingCaller{}, connection: "openai", meter: &recordingMeter{}},
		"a call that did not answer": {
			caller: &shapingCaller{outcome: models.OutcomeTransient}, connection: anthropic,
			meter: &recordingMeter{}, calls: 1,
		},
		"a text over the budget": {
			caller:     &shapingCaller{outcome: models.OutcomeAnswered, output: map[string]any{"text": long}},
			connection: anthropic, meter: &recordingMeter{}, calls: 1, shaping: true,
		},
		"an answer with no text": {
			caller:     &shapingCaller{outcome: models.OutcomeAnswered, output: "not an object"},
			connection: anthropic, meter: &recordingMeter{}, calls: 1, shaping: true,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			outcome := shapedSearch(t, shapingStore(c.caller, c.connection), c.meter)
			first, _ := outcome.Output[0].(map[string]any)
			if c.caller.calls != c.calls || first["shaped"] != nil || first["text"] == nil || outcome.Chosen != nil ||
				(outcome.Value["shaping"] != nil) != c.shaping {
				t.Fatalf("calls %d, first %v, value %v", c.caller.calls, first, outcome.Value["shaping"])
			}
		})
	}
}
