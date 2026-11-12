package engine_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const notifyStep = `{"id":"tell","kind":"notify","via":{"slack":"#support"},"reads":["order.id"]}`

func TestANotifyStepWritesOneOutboxMessageAndEmitsNotifySent(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("tell", workertest.Script{
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				return wire.ExecuteResponse{Preview: "Refunded 120 EUR"}, nil
			},
		})
		runID := b.runToRest(planOf(t, notifyStep), nil)
		messages, err := b.store.Outbox()
		if err != nil {
			t.Fatalf("outbox: %v", err)
		}
		if len(messages) != 1 || messages[0].Channel != slackChannel || messages[0].To != "#support" ||
			messages[0].Text != "Refunded 120 EUR" {
			t.Errorf("got %+v, want one message to #support", messages)
		}
		found := b.events(runID)
		if got := named(found, events.NameNotifySent); len(got) != 1 || got[0].Value["channel"] != slackChannel {
			t.Errorf("got %+v, want one notify.sent on slack", got)
		}
		b.expectValidStream(runID)
	})
}

func TestANotifyWithInlineTextSendsThatText(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.runToRest(planOf(t, `{"id":"tell","kind":"notify","via":{"slack":"#s"},"text":"Hello"}`), nil)
		messages, err := b.store.Outbox()
		if err != nil {
			t.Fatalf("outbox: %v", err)
		}
		if len(messages) != 1 || messages[0].Text != "Hello" {
			t.Errorf("got %+v, want the inline text", messages)
		}
	})
}

func TestANotifyThatFailsWritesNothing(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("tell", alwaysFails())
		b.runToRest(planOf(t, notifyStep), nil)
		messages, err := b.store.Outbox()
		if err != nil {
			t.Fatalf("outbox: %v", err)
		}
		if len(messages) != 0 {
			t.Errorf("got %+v, want no message", messages)
		}
	})
}

func TestPlanOnFailedAlertWritesAnOutboxMessage(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("first", alwaysFails())
		p := decodePlan(t, `{"plan":1,"agent":"demo","version":"1.0.0","steps":[`+codeA+`],`+
			`"onFailed":{"action":"alert","via":{"slack":"#support-ai"}}}`)
		b.runToRest(p, nil)
		messages, err := b.store.Outbox()
		if err != nil {
			t.Fatalf("outbox: %v", err)
		}
		if len(messages) != 1 || messages[0].To != "#support-ai" {
			t.Errorf("got %+v, want one alert to #support-ai", messages)
		}
	})
}
