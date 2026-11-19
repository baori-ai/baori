package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func refundModels() *models.Table {
	price := eur(0.01, 0.01)
	table := liveTable()
	table.Models["cheap"] = []models.Entry{
		{Driver: anthropic, Connection: anthropic, Model: haiku, MaxTokens: 100, Price: price},
	}
	table.Models["strong"] = []models.Entry{
		{Driver: anthropic, Connection: anthropic, Model: sonnet, MaxTokens: 100, Price: price},
	}
	return table
}

func TestAc58TheShopRefundInLiveModeRecallsSearchesAndFinishesOnTheDurableStore(t *testing.T) {
	inBubble(t, func(b *bench) {
		kept, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
		if err != nil {
			t.Fatalf("opening the store: %v", err)
		}
		defer func() { _ = kept.Close() }()
		policies := &refundPlan(t).Steps[1]
		books := kept.Knowledge(embedded.Name)
		if _, err := knowledge.ReadFolders(context.Background(), books, os.DirFS(shopFolder), policies); err != nil {
			t.Fatalf("syncing the policies folder: %v", err)
		}
		caller := &scripted{answers: map[string][]models.Answer{
			haiku:  {answered(map[string]any{answerKey: refundTopic}, 10), answered(map[string]any{answerKey: refundTopic}, 10)},
			sonnet: {answered(map[string]any{textKey: "Hi Nadia"}, 10), answered(map[string]any{textKey: "Hi Nadia"}, 10)},
		}}
		b.engine.Close()
		b.engine = engine.New(engine.Options{
			Approvers: approverstest.Shop(),
			Store:     b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeLive, IDs: b.ids, Logger: discardLogger(),
			Connections: &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
				"shop":     {Driver: connections.DriverHTTP},
				"payments": {Driver: connections.DriverHTTP},
			}},
			Memory: &memorystep.Store{
				Driver: kept.Memory(embedded.Name), Name: embedded.Name, Key: []byte(benchKey), Real: true, Durable: true,
			},
			Knowledge: &knowledgestep.Store{Driver: books, Name: embedded.Name},
			Models:    &engine.Models{Table: refundModels(), Callers: map[string]models.Caller{anthropic: caller}},
		})
		wait := func() { sweptAfter(t, b, 11*time.Minute) }
		first := liveTicket(b, wait)
		expect(t, "the first recall is the defaults", recalledDefaults(b, first), true)
		found, _ := b.stepResult(first, "policies").Output.([]any)
		expect(t, "the search found the returns passage", len(found) > 0, true)
		second := liveTicket(b, wait)
		expect(t, "the second ticket remembers", asText(t, recalled(b, second)), `{"contacts":1,"lastTopic":"refund"}`)
	})
}

// liveTicket runs one of Sara's tickets asking about a return in live mode, approving what a person would approve.
func liveTicket(b *bench, wait func()) string {
	b.t.Helper()
	ticket := scriptTicket(b, sara)
	b.stub.On("policies", workertest.Script{Map: mapTo("Can I return shoes?", bodyRead)})
	runID := b.runToRest(refundPlan(b.t), ticket)
	for round := range 5 {
		if pending, _ := b.store.PendingApprovals(); len(pending) > 0 {
			answer := approveWith(nil)
			answer.By = []string{"sara", "maya", "b", "bo", "olu"}[round]
			b.answer(pending[0].ID, answer)
			continue
		}
		wait()
		b.engine.Wait()
	}
	expect(b.t, "status", b.status(runID), store.RunCompleted)
	return runID
}

// sweptAfter lets time pass and runs the sweep, so a wait parked past the park threshold resumes from its wake.
func sweptAfter(t *testing.T, b *bench, d time.Duration) {
	t.Helper()
	time.Sleep(d)
	expireNow(t, b.engine)
	b.engine.Wait()
}
