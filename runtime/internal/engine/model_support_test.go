package engine_test

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/store"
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

func eur(in, out float64) models.Price {
	return models.Price{In: in, Out: out, Currency: fakeEUR}
}

// liveTable lists cheap as haiku then sonnet, both at one euro a thousand tokens each way, so a call of 10 tokens in
// and 0 out costs one cent.
func liveTable() *models.Table {
	price := eur(1000, 1000)
	return &models.Table{Format: 1, Models: map[string][]models.Entry{
		"cheap": {
			{Driver: anthropic, Connection: anthropic, Model: haiku, MaxTokens: 100, Price: price},
			{Driver: anthropic, Connection: anthropic, Model: sonnet, MaxTokens: 100, Price: price},
		},
		"single": {{Driver: anthropic, Connection: anthropic, Model: haiku, MaxTokens: 100, Price: price}},
	}, Prompts: map[string]string{"classify": "Classify the ticket."}}
}

func (b *bench) useModels(caller models.Caller) {
	b.useSpend(caller, nil)
}

// useSpend calls models through the caller and keeps month spend in the given record.
func (b *bench) useSpend(caller models.Caller, record store.Spend) {
	b.engine.Close()
	b.engine = engine.New(engine.Options{
		Approvers: approverstest.Shop(),
		Store:     b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeFakes, IDs: b.ids,
		Logger: slog.New(slog.DiscardHandler), Spend: record,
		Models: &engine.Models{Table: liveTable(), Callers: map[string]models.Caller{anthropic: caller}},
	})
}

func runLive(b *bench, caller models.Caller, text string) string {
	b.t.Helper()
	b.useModels(caller)
	runID := b.runToRest(decodePlan(b.t, text), map[string]any{})
	b.expectValidStream(runID)
	return runID
}

func answered(output map[string]any, in int) models.Answer {
	id, _ := output[answerKey].(string)
	return models.Answer{Outcome: models.OutcomeAnswered, Output: output, TokensIn: in, RequestID: "req_" + id}
}

func outcome(name string) models.Answer {
	return models.Answer{Outcome: name, Reason: "the provider answered " + name}
}

const (
	haiku     = "haiku"
	sonnet    = "sonnet"
	anthropic = "anthropic"
	answerKey = "type"
	aiOutput  = `"output":{"type":"object","required":["type"],"properties":{"type":{"type":"string"}}}`
	aiCheap   = `{"id":"type","kind":"ai","step":"classify","model":"cheap",` + aiOutput + `}`
	aiSingle  = `{"id":"type","kind":"ai","step":"classify","model":"single",` + aiOutput + `}`
	aiSecond  = `{"id":"again","kind":"ai","step":"classify","model":"single",` + aiOutput + `}`
	aiFallen  = `{"id":"type","kind":"ai","step":"classify","model":"single",` + aiOutput +
		`,"orUse":{"id":"template","kind":"code"}}`
	afterCode = `{"id":"after","kind":"code"}`
)

// livePlan grants the anthropic connection and sets a run budget in euro.
func livePlan(budget string, steps ...string) string {
	return `{"plan":1,"agent":"demo","version":"1.0.0","connections":["anthropic:read"],` +
		`"budget":{"run":{"money":{"amount":` + budget + `,"currency":"EUR"}}},"steps":[` + strings.Join(steps, ",") + `]}`
}

func customOf(found []events.Event, name string) []map[string]any {
	values := []map[string]any{}
	for _, event := range found {
		if event.Type == events.TypeCustom && event.Name == name {
			values = append(values, event.Value)
		}
	}
	return values
}
