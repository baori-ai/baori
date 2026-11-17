package engine_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/slack"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	handOverGate = `{"id":"check","kind":"gate","title":"the order is paid","condition":{"reads":["a"]},` +
		`"otherwise":{"action":"handover","to":"support"}}`
	supportFile = `{"format":1,"people":{` +
		`"maya":{"roles":["support"],"channels":{"slack":"U0MAYA"}},` +
		`"omar":{"roles":["support","finance"],` +
		`"channels":{"slack":"U0OMAR","teams":"00000000-0000-4000-8000-000000000001"}},` +
		`"sara":{"roles":["finance"],"channels":{"slack":"U0SARA"}}}}`
)

// handOverBench runs a plan on an engine whose approval channel is a Slack fake and whose approvers file is real.
func handOverBench(t *testing.T) (*bench, *slack.Fake, *channels.Service) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "approvers.json")
	if err := os.WriteFile(path, []byte(supportFile), 0o600); err != nil {
		t.Fatal(err)
	}
	b := newBench(t)
	fake := slack.NewFake()
	cards := channels.New(channels.Options{
		Store: b.store, Drivers: map[string]channels.Driver{"slack": fake}, Console: "http://127.0.0.1:4317",
		Clock: instantClock{}, Logger: slog.New(slog.DiscardHandler),
	})
	b.engine = engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
		Approvers: approvers.File{Path: path}, Channels: cards,
	})
	t.Cleanup(b.engine.Close)
	return b, fake, cards
}

// expectTeamMessage fails unless the outbox holds one message to the support team naming the gate.
func expectTeamMessage(t *testing.T, b *bench) {
	t.Helper()
	messages, err := b.store.Outbox()
	if err != nil || len(messages) != 1 || messages[0].Channel != "team" || messages[0].To != "support" ||
		!strings.Contains(messages[0].Text, "the order is paid") {
		t.Fatalf("the outbox holds %+v (%v), want one message to the support team naming the gate", messages, err)
	}
}

// toldPeople gives the Slack user ids the fake posted a message to.
func toldPeople(fake *slack.Fake) map[string]bool {
	told := map[string]bool{}
	for _, sent := range fake.Sent() {
		for _, person := range []string{"U0MAYA", "U0OMAR", "U0SARA"} {
			if sent.Method == "chat.postMessage" && strings.Contains(string(sent.Body), `"channel":"`+person+`"`) {
				told[person] = true
			}
		}
	}
	return told
}

func TestTD01M6KW9YJMAC40GateHandoverTellsTheTeam(t *testing.T) {
	b, fake, cards := handOverBench(t)
	b.stub.On("check", workertest.Script{Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
		return wire.ConditionResponse{Result: false}, nil
	}})
	runID := b.runToRest(planOf(t, handOverGate), nil)
	cards.Wait()
	b.engine.Wait()
	expectTeamMessage(t, b)
	told := toldPeople(fake)
	if !told["U0MAYA"] || !told["U0OMAR"] || told["U0SARA"] {
		t.Errorf("the notes reached %v, want each support role holder and nobody else", told)
	}
	for _, sent := range fake.Sent() {
		if !strings.Contains(string(sent.Body), "handed to support") || strings.Contains(string(sent.Body), `"actions"`) {
			t.Errorf("a note reads %s, want the hand-over with nothing to answer", sent.Body)
		}
	}
	if got := len(named(b.events(runID), events.NameGateStopped)); got != 1 {
		t.Errorf("got %d gate.stopped events, want one", got)
	}
	expect(t, "status", b.status(runID), store.RunStopped)
}
