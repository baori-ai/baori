package engine_test

import (
	"context"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const crunchStep = `{"id":"crunch","kind":"code","step":"c"}`

// crunching runs one code step that takes the given time, under the profile named, and gives its near_ceiling events.
func crunching(b *bench, profile string, takes time.Duration) []events.Event {
	b.t.Helper()
	crunch := func(ctx context.Context, _ wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		select {
		case <-time.After(takes):
		case <-ctx.Done():
		}
		return wire.ExecuteResponse{Output: map[string]any{"ok": true}}, nil
	}
	b.stub.On("crunch", workertest.Script{Execute: crunch})
	head := `{"plan":1,"agent":"demo","version":"1.0.0","input":{},`
	if profile != "" {
		head += `"profile":"` + profile + `",`
	}
	runID, err := b.engine.Start(engine.StartRequest{Plan: decodePlan(b.t, head+`"steps":[`+crunchStep+`]}`)})
	if err != nil {
		b.t.Fatal(err)
	}
	b.engine.Wait()
	if b.status(runID) != store.RunCompleted {
		b.t.Errorf("the run ended %s", b.status(runID))
	}
	var near []events.Event
	for _, event := range b.events(runID) {
		if event.Name == events.NameWorkNearCeiling {
			near = append(near, event)
		}
	}
	return near
}

func TestAC13AC14WorkPastEightyPercentOfTheTestFastCeilingFiresOnceNamingTheStepAndTimeLeft(t *testing.T) {
	inBubble(t, func(b *bench) {
		near := crunching(b, "test-fast", 55*time.Second)
		if len(near) != 1 {
			t.Fatalf("near_ceiling fired %d times, want once", len(near))
		}
		value := near[0].Value
		step, _ := value["step"].(*events.StepRef)
		if step == nil || step.Path != "crunch" || value["attempt"] != 1 || value["timeLeftMs"] != int64(12000) {
			t.Errorf("the event says %v", value)
		}
	})
}

func TestAC15WorkWellUnderTheCeilingOrOnAServerWithNoCeilingFiresNothing(t *testing.T) {
	inBubble(t, func(b *bench) {
		if near := crunching(b, "test-fast", 10*time.Second); len(near) != 0 {
			t.Errorf("work well under the ceiling fired %v", near)
		}
	})
	inBubble(t, func(b *bench) {
		if near := crunching(b, "", 2*time.Hour); len(near) != 0 {
			t.Errorf("a server with no ceiling fired %v", near)
		}
	})
}
