package waking_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/waking"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

const database = "baori-run-one"

var errGone = errors.New("the database is gone")

// told is one answer of the board.
type told struct {
	awake bool
	err   error
}

func TestAC94ALateFailureIsToldToEachAskOfTheMinuteAndSendsNothingMore(t *testing.T) {
	start := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	clock, board, sent := scheduler.NewManualClock(start), &waking.Board{}, 0
	finish, sending := make(chan struct{}), make(chan struct{})
	send := func(context.Context) error {
		sent++
		close(sending)
		<-finish
		return errGone
	}
	first := make(chan told)
	go func() {
		awake, err := board.Wake(t.Context(), clock, database, send)
		first <- told{awake, err}
	}()
	<-sending
	clock.Set(start.Add(waking.AnswerWithin + time.Second))
	if got := <-first; got.awake || got.err != nil {
		t.Fatalf("AC-94 an ask answered in time said %+v, want waking", got)
	}
	close(finish)
	for range 3 {
		if awake, err := board.Wake(t.Context(), clock, database, send); awake || !errors.Is(err, errGone) || sent != 1 {
			t.Fatalf("AC-94 a repeat after the failure said %v, %v and %d were sent", awake, err, sent)
		}
	}
	clock.Set(start.Add(waking.Quiet + time.Second))
	well := func(context.Context) error { sent++; return nil }
	if awake, err := board.Wake(t.Context(), clock, database, well); !awake || err != nil || sent != 2 {
		t.Fatalf("AC-94 an ask after the minute said %v, %v and %d were sent", awake, err, sent)
	}
}

func TestAC94TheStatementGoesOnWhenItsCallerHasGoneAndEachDatabaseHasItsOwn(t *testing.T) {
	clock, board := scheduler.NewManualClock(time.Now()), &waking.Board{}
	ctx, leave := context.WithCancel(t.Context())
	finish, ended := make(chan struct{}), make(chan error, 1)
	send := func(ctx context.Context) error {
		leave()
		<-finish
		ended <- ctx.Err()
		return nil
	}
	if awake, err := board.Wake(ctx, clock, database, send); awake || !errors.Is(err, context.Canceled) {
		t.Fatalf("AC-94 an ask whose caller left said %v, %v", awake, err)
	}
	other := false
	if awake, err := board.Wake(t.Context(), clock, "baori-run-two", func(context.Context) error {
		other = true
		return nil
	}); !awake || err != nil || !other {
		t.Fatalf("AC-94 another database said %v, %v, sent %v", awake, err, other)
	}
	close(finish)
	if err := <-ended; err != nil {
		t.Fatalf("AC-94 the statement ended with its caller: %v", err)
	}
}
