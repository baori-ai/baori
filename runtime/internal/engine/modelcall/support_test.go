package modelcall_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/engine/modelcall"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	haiku     = "haiku"
	sonnet    = "sonnet"
	anthropic = "anthropic"
	answerKey = "type"
	cheap     = "cheap"
	single    = "single"
	currency  = "EUR"
	granted   = "anthropic:read"
	prompt    = "Classify the ticket."
)

// scripted answers each pinned model from its own list, and blocks until the call's limit when the list is spent.
type scripted struct {
	mu      sync.Mutex
	answers map[string][]models.Answer
	calls   []models.Request
	at      []time.Time
}

func (s *scripted) Call(ctx context.Context, req models.Request) models.Answer {
	s.mu.Lock()
	s.calls = append(s.calls, req)
	s.at = append(s.at, time.Now())
	list := s.answers[req.Model]
	if len(list) > 0 {
		s.answers[req.Model] = list[1:]
	}
	s.mu.Unlock()
	if len(list) == 0 {
		<-ctx.Done()
		return models.Answer{Outcome: models.OutcomeTransient, Reason: "the connection failed"}
	}
	return list[0]
}

func (s *scripted) models() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	called := []string{}
	for _, req := range s.calls {
		called = append(called, req.Model)
	}
	return called
}

// emitted is one custom event the attempts gave their host.
type emitted struct {
	name  string
	value map[string]any
}

// host is a run with a budget ledger, a schema that asks for a string under type, and a real clock.
type host struct {
	ledger  *ledger.Ledger
	events  []emitted
	stopped []string
	settled []string
	parks   bool
	texts   []piece
}

// piece is one model.text the attempts sent live.
type piece struct {
	attempt  string
	sequence int
	text     string
}

func (h *host) Now() time.Time { return time.Now() }

func (h *host) Text(attemptID string, sequence int, text string) {
	h.texts = append(h.texts, piece{attempt: attemptID, sequence: sequence, text: text})
}

// budgeted is a run with a run budget in euro that has spent the given amount before the step.
func budgeted(budget, spent float64) *host {
	h := &host{ledger: ledger.New(nil, ledger.Limit{
		Name: ledger.EnvelopeRun, Envelope: &plan.Envelope{Money: &plan.Money{Amount: budget, Currency: currency}},
	})}
	if spent > 0 {
		h.ledger.Count("before", &events.Cost{Money: &plan.Money{Amount: spent, Currency: currency}})
	}
	return h
}

func (h *host) Emit(name string, value map[string]any) {
	h.events = append(h.events, emitted{name: name, value: value})
}

func (h *host) Reserve(id string, worst *events.Cost) *ledger.Refusal {
	return h.ledger.Reserve(id, "type", worst, nil)
}

func (h *host) Settle(id string, cost *events.Cost, estimate bool) {
	h.settled = append(h.settled, id)
	h.ledger.Settle(id, cost, estimate)
}

func (h *host) Park(refusal *ledger.Refusal, _ string) bool {
	return h.parks && refusal.Envelope == ledger.EnvelopeRun
}

func (h *host) StopOnce(sentence string) bool {
	h.stopped = append(h.stopped, sentence)
	return len(h.stopped) == 1
}

func (h *host) Check(output any) (any, error) {
	object, _ := output.(map[string]any)
	if _, ok := object[answerKey].(string); !ok {
		return nil, errors.New("the output needs a string under type")
	}
	return output, nil
}

func (h *host) Sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *host) named(name string) []map[string]any {
	values := []map[string]any{}
	for _, event := range h.events {
		if event.name == name {
			values = append(values, event.value)
		}
	}
	return values
}

func (h *host) outcomes() []string {
	names := []string{}
	for _, value := range h.named(events.NameModelAttempt) {
		names = append(names, value["outcome"].(string))
	}
	return names
}

// liveModels lists cheap as haiku then sonnet, both at one euro a thousand tokens each way, so a call of 10 tokens in
// and 0 out costs one cent.
func liveModels(caller models.Caller) *modelcall.Models {
	price := models.Price{In: 1000, Out: 1000, Currency: currency}
	return &modelcall.Models{Table: &models.Table{Format: 1, Models: map[string][]models.Entry{
		cheap: {
			{Driver: anthropic, Connection: anthropic, Model: haiku, MaxTokens: 100, Price: price},
			{Driver: anthropic, Connection: anthropic, Model: sonnet, MaxTokens: 100, Price: price},
		},
		single: {{Driver: anthropic, Connection: anthropic, Model: haiku, MaxTokens: 100, Price: price}},
	}, Prompts: map[string]string{"classify": prompt}}, Callers: map[string]models.Caller{
		anthropic: caller,
	}}
}

// stepOf asks a model of the given name with the anthropic connection granted.
func stepOf(model string) modelcall.Step {
	return modelcall.Step{
		Path: "type", Name: "classify", Model: model, Input: map[string]any{}, Agent: "demo",
		Connections: []string{granted},
	}
}

// run makes the step's attempts inside a time bubble, so waits and time limits pass at once.
func run(t *testing.T, caller *scripted, step modelcall.Step, h *host) store.StepResult {
	t.Helper()
	var res store.StepResult
	synctest.Test(t, func(*testing.T) {
		res = modelcall.Run(context.Background(), liveModels(caller), step, h)
	})
	return res
}

func answered(output map[string]any, in int) models.Answer {
	id, _ := output[answerKey].(string)
	return models.Answer{Outcome: models.OutcomeAnswered, Output: output, TokensIn: in, RequestID: "req_" + id}
}

func outcome(name string) models.Answer {
	return models.Answer{Outcome: name, Reason: "the provider answered " + name}
}

// worstOf is the most one call of the single model can cost for the step stepOf makes, quoting an error on a retry.
func worstOf(quote string) float64 {
	entry := liveModels(nil).Table.Entries(single)[0]
	req := models.Request{
		Model: haiku, Prompt: prompt, Input: map[string]any{}, MaxTokens: entry.MaxTokens, Quote: quote,
	}
	return entry.MostCost(req).Money.Amount
}

// worstTokens is the most tokens one call of the single model can use for the step stepOf makes.
func worstTokens() int {
	entry := liveModels(nil).Table.Entries(single)[0]
	req := models.Request{
		Model: haiku, Prompt: prompt, Input: map[string]any{}, MaxTokens: entry.MaxTokens,
	}
	worst := entry.MostCost(req)
	return worst.TokensIn + worst.TokensOut
}
