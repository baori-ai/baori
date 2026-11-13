package engine_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const schemaWrite = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write",` +
	`"input":{"type":"object","required":["orderId"],"properties":{"orderId":{"type":"string"}}}}`

func TestAC10AMalformedMapAnswerOnAPlainWriteIsRefusedAndNeverExecuted(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input any
	}{
		{"an empty answer", nil},
		{"an input of null", nil},
		{"an input of text", "x"},
		{"an object missing the field", map[string]any{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				b.stub.On(refundPath, workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
					return wire.MapResponse{Input: tc.input}, nil
				}})
				runID := b.runToRest(planOf(t, schemaWrite), nil)
				res := b.stepResult(runID, refundPath)
				expect(t, "status", res.Status, store.StepRefused)
				if !strings.Contains(res.Error, "does not fit its tool") {
					t.Errorf("got %q, want the mapped input refused", res.Error)
				}
				expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
			})
		})
	}
}

func TestTD01M6JTNX3KAWellFormedMapAnswerStillSendsAndAToolWithNoSchemaTakesAnyObject(t *testing.T) {
	for _, step := range []string{schemaWrite, loneWrite} {
		inBubble(t, func(b *bench) {
			t := b.t
			b.stub.On(refundPath, workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
				return wire.MapResponse{Input: map[string]any{orderKey: "1042"}}, nil
			}})
			runID := b.runToRest(planOf(t, step), nil)
			expect(t, "status", b.stepResult(runID, refundPath).Status, events.StatusDone)
			expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
		})
	}
}
