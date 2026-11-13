package engine_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func TestTechDebtTD01M79D14W1WHVX3YD0SREF972TTheShopRefundInLiveModeFailsAtItsFirstRecall(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.engine.Close()
		b.engine = engine.New(engine.Options{
			Store: b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeLive, IDs: b.ids, Logger: discardLogger(),
			Memory: &memorystep.Store{NoDriver: memorystep.LiveStoreLater},
			Models: &engine.Models{Table: liveTable(), Callers: map[string]models.Caller{}},
		})
		b.stub.On(notesPath, workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: sara, Reads: []string{customerIDRead}}, nil
		}})
		runID := b.runToRest(refundPlan(t), refundTicket())
		expect(t, "status", b.status(runID), store.RunFailed)
		expect(t, "the sentence", b.stepResult(runID, notesPath).Error,
			"this guard has no memory store: customer-notes cannot recall; "+memorystep.LiveStoreLater)
		expect(t, "the sentence names run 2", memorystep.LiveStoreLater,
			"live mode has no memory store yet, the live store arrives in run 2 of memory and knowledge; "+
				"run in fakes mode until then")
	})
}
