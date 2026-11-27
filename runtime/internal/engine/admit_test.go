package engine_test

import (
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
)

// @obligation UE-32
// TestUE32AdmitIsAskedBeforeEachRunStarts proves the engine asks Admit before a run starts, as a test environment's run
// ceiling: a refusal records no run and calls no tool, an admitted run runs.
func TestUE32AdmitIsAskedBeforeEachRunStarts(t *testing.T) {
	inBubble(t, func(b *bench) {
		paused := errors.New("this test environment has used its runs for today")
		var asked atomic.Int32
		refuse := true
		e := engine.New(engine.Options{
			Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
			Admit: func() error {
				asked.Add(1)
				if refuse {
					return paused
				}
				return nil
			},
		})
		b.t.Cleanup(e.Close)
		var calls atomic.Int32
		counted(b, "first", &calls, nil)
		if _, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)}); !errors.Is(err, paused) {
			t.Fatalf("a refused run started: %v", err)
		}
		e.Wait()
		if calls.Load() != 0 {
			t.Fatalf("a refused run called %d tools", calls.Load())
		}
		refuse = false
		if _, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)}); err != nil {
			t.Fatal(err)
		}
		e.Wait()
		if calls.Load() != 1 || asked.Load() != 2 {
			t.Fatalf("an admitted run called %d tools after %d asks", calls.Load(), asked.Load())
		}
	})
}
