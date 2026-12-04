package engine_test

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// @obligation INV-5
func TestAWriteAnsweredAfterACleanStopBeganIsNeverSentAgainUnderANewId(t *testing.T) {
	inBubble(t, func(b *bench) {
		release := make(chan struct{})
		sent := make(chan struct{}, 1)
		executeScript(b, "1042", func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			sent <- struct{}{}
			<-release
			return wire.ExecuteResponse{Output: map[string]any{"ok": true}}, nil
		})
		runID := b.start(planOf(b.t, refundNoIdempotency, afterStep), nil)
		<-sent
		synctest.Wait()
		closed := make(chan struct{})
		go func() {
			b.engine.Close()
			close(closed)
		}()
		synctest.Wait()
		close(release)
		<-closed
		expectLeftRunning(b, runID)
		first := b.stub.CallsTo(workertest.EndpointExecute, refundPath)
		expect(b.t, "sends before the restart", len(first), 1)
		again := b.newEngine(engine.ModeFakes)
		defer again.Close()
		if err := again.ResumeLapsed(); err != nil {
			b.t.Fatal(err)
		}
		again.Wait()
		calls := b.stub.CallsTo(workertest.EndpointExecute, refundPath)
		expect(b.t, "sends after the restart", len(calls), 1)
		unresolved, err := b.store.Unresolved(runID)
		if err != nil || len(unresolved) != 1 || unresolved[0].ID != first[0].OperationID {
			t.Errorf("got %+v, %v, want the one operation %s", unresolved, err, first[0].OperationID)
		}
		expect(b.t, "status", b.status(runID), store.RunParked)
	})
}
