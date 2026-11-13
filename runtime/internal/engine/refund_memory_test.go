package engine_test

import (
	"fmt"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	sara      = "c-42"
	nadia     = "c-43"
	notesPath = "customerNotes"
	keepPath  = "rememberCustomerNotes"
	flagPath  = "secondContact"
)

func ticketFrom(b *bench, customer string) string {
	b.t.Helper()
	ticket := scriptTicket(b, customer)
	runID := b.runToRest(refundPlan(b.t), ticket)
	expect(b.t, "status", b.status(runID), store.RunCompleted)
	return runID
}

// scriptTicket answers every path of the refund for a ticket of the given customer, and gives the ticket.
func scriptTicket(b *bench, customer string) map[string]any {
	b.t.Helper()
	scriptRefund(b, 40)
	about := func(req wire.MapRequest) (wire.MapResponse, error) {
		if req.Part == wire.PartWith {
			return wire.MapResponse{Input: map[string]any{lastTopicKey: refundTopic}, Reads: []string{topicRead}}, nil
		}
		return wire.MapResponse{Input: customer, Reads: []string{customerIDRead}}, nil
	}
	order := fmt.Sprintf("20%02d", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)))
	b.stub.On("lookups.order", workertest.Script{
		Map: mapTo(map[string]any{orderKey: order}, "input.orderId"),
		Execute: outputs(map[string]any{
			"id": order, totalKey: 40.0, currencyKey: fakeEUR, "status": "delivered",
		}).Execute,
	})
	b.stub.On("largeRefund", workertest.Script{
		Map: mapTo(map[string]any{orderKey: order, amountKey: 40.0, subjectKind: customerName},
			orderTotalRead, "order.id", "customer.name"),
		Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
			return wire.ConditionResponse{Result: false}, nil
		},
	})
	b.stub.On(refundPath, workertest.Script{
		Map:     mapTo(map[string]any{orderKey: order, amountKey: 40.0}, "order.id", "largeRefund.amount"),
		Execute: outputs(map[string]any{"ok": true, amountKey: 40.0, referenceKey: "re_" + order}).Execute,
	})
	b.stub.On(notesPath, workertest.Script{Map: about})
	b.stub.On(keepPath, workertest.Script{Map: about})
	ticket := refundTicket()
	ticket[customerKey] = customer
	return ticket
}

func recalled(b *bench, runID string) map[string]any {
	b.t.Helper()
	note, _ := b.stepResult(runID, notesPath).Output.(map[string]any)
	return note
}

func recalledDefaults(b *bench, runID string) bool {
	b.t.Helper()
	for _, event := range named(b.events(runID), events.NameMemoryRecalled) {
		defaults, _ := event.Value["defaults"].(bool)
		return defaults
	}
	b.t.Fatalf("no memory.recalled event")
	return false
}

func TestAc48Demo1Check1AFirstTicketRecallsTheDefaultsAndLeavesContactsOne(t *testing.T) {
	inBubble(t, func(b *bench) {
		first := ticketFrom(b, sara)
		expect(t, "first recall is the defaults", recalledDefaults(b, first), true)
		expect(t, "first contacts", asText(t, recalled(b, first)), `{"contacts":0}`)
		expect(t, "the second contact path on a first ticket", b.stepResult(first, flagPath).Status, events.StatusSkipped)
		next := ticketFrom(b, sara)
		expect(t, "the note after the first ticket", asText(t, recalled(b, next)), `{"contacts":1,"lastTopic":"refund"}`)
	})
}

func TestAc49Demo1Check2ASecondTicketGivesTheDraftTheNoteAndTakesTheSecondContactPath(t *testing.T) {
	inBubble(t, func(b *bench) {
		ticketFrom(b, sara)
		second := ticketFrom(b, sara)
		expect(t, "second recall is the defaults", recalledDefaults(b, second), false)
		maps := b.stub.CallsTo(workertest.EndpointMap, "reply")
		var req wire.MapRequest
		decodeRaw(t, maps[len(maps)-1].Raw, &req)
		received := asText(t, req.Context[notesPath])
		expect(t, "the note the draft step receives", received, `{"contacts":1,"lastTopic":"refund"}`)
		expect(t, "the second contact path", b.stepResult(second, flagPath).Status, events.StatusDone)
		sent := named(b.events(second), events.NameNotifySent)
		expect(t, "the line on the owner's list", len(sent) > 0 && sent[0].Value["to"] == "#support", true)
		third := ticketFrom(b, sara)
		expect(t, "contacts after the second ticket", recalled(b, third)["contacts"], any(2.0))
	})
}

func TestAc50Demo1Check3AnotherCustomerSeesNothingOfTheFirst(t *testing.T) {
	inBubble(t, func(b *bench) {
		ticketFrom(b, sara)
		ticketFrom(b, sara)
		other := ticketFrom(b, nadia)
		expect(t, "the other customer's recall is the defaults", recalledDefaults(b, other), true)
		expect(t, "the other customer's note", asText(t, recalled(b, other)), `{"contacts":0}`)
		expect(t, "the other customer's path", b.stepResult(other, flagPath).Status, events.StatusSkipped)
	})
}
