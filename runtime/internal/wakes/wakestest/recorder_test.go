package wakestest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

func TestTheRecorderKeepsEveryCallAndFailsThoseItIsToldTo(t *testing.T) {
	recorder := &wakestest.Recorder{}
	ctx := context.Background()
	wake := wakes.Wake{Kind: wakes.KindSweep, Name: "expire-a"}
	cadence := entries.Schedule{Cadence: "daily", Zone: "UTC"}
	if err := errors.Join(recorder.Once(ctx, wake), recorder.Repeat(ctx, wake, cadence),
		recorder.Cancel(ctx, wake)); err != nil {
		t.Fatal(err)
	}
	refused := errors.New("refused")
	recorder.FailWith(func(call wakestest.Call) error {
		if call.Verb == wakestest.VerbOnce {
			return refused
		}
		return nil
	})
	if err := recorder.Once(ctx, wake); !errors.Is(err, refused) {
		t.Errorf("got %v, want the refusal", err)
	}
	if err := recorder.Cancel(ctx, wake); err != nil {
		t.Errorf("got %v", err)
	}
	if len(recorder.Calls()) != 5 || len(recorder.Of(wakestest.VerbOnce)) != 2 ||
		recorder.Of(wakestest.VerbRepeat)[0].Cadence != cadence {
		t.Errorf("got %+v", recorder.Calls())
	}
}
