package waking_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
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

// ask asks the board on a goroutine of its own, and hands back where its answer comes.
func ask(
	t *testing.T, board *waking.Board, clock scheduler.Clock, send func(context.Context) error,
) <-chan told {
	t.Helper()
	answer := make(chan told, 1)
	go func() {
		awake, err := board.Wake(t.Context(), clock, database, send)
		answer <- told{awake, err}
	}()
	return answer
}

func TestAC94AsksJoinTheStatementOnItsWayEvenAfterTheMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
		clock, board, finish := scheduler.NewManualClock(start), &waking.Board{}, make(chan struct{})
		var sent atomic.Int32
		send := func(context.Context) error {
			sent.Add(1)
			<-finish
			return nil
		}
		first, second := ask(t, board, clock, send), ask(t, board, clock, send)
		synctest.Wait()
		if got := sent.Load(); got != 1 {
			t.Errorf("AC-94 two asks at once sent %d statements, want 1", got)
		}
		clock.Set(start.Add(waking.Quiet + time.Second))
		for _, answer := range []<-chan told{first, second} {
			if got := <-answer; got.awake || got.err != nil {
				t.Errorf("AC-94 an ask whose statement is on its way said %+v, want waking", got)
			}
		}
		late := ask(t, board, clock, send)
		synctest.Wait()
		if got := sent.Load(); got != 1 {
			t.Errorf("AC-94 an ask after the minute made it %d statements with one still on its way, want 1", got)
		}
		close(finish)
		if got := <-late; !got.awake || got.err != nil {
			t.Errorf("AC-94 the ask that joined late said %+v, want awake", got)
		}
	})
}

func TestAC94AFailureWhileItsCallersWaitIsToldToThemAndTheNextAskSendsAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		clock, board, finish := scheduler.NewManualClock(time.Now()), &waking.Board{}, make(chan struct{})
		var sent atomic.Int32
		gone := func(context.Context) error {
			sent.Add(1)
			<-finish
			return errGone
		}
		first, second := ask(t, board, clock, gone), ask(t, board, clock, gone)
		synctest.Wait()
		close(finish)
		for _, answer := range []<-chan told{first, second} {
			if got := <-answer; got.awake || !errors.Is(got.err, errGone) {
				t.Errorf("AC-94 an ask that waited for the failure said %+v, want %v", got, errGone)
			}
		}
		if got := sent.Load(); got != 1 {
			t.Errorf("AC-94 two asks at once sent %d statements, want 1", got)
		}
		well := func(context.Context) error { sent.Add(1); return nil }
		if got := <-ask(t, board, clock, well); !got.awake || got.err != nil || sent.Load() != 2 {
			t.Errorf("AC-94 the ask after the failure said %+v and %d were sent, want awake and 2", got, sent.Load())
		}
	})
}

func TestAC94ALateFailureIsToldToEachAskOfTheMinuteAndSendsNothingMore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
		clock, board, sent := scheduler.NewManualClock(start), &waking.Board{}, 0
		finish, sending := make(chan struct{}), make(chan struct{})
		send := func(context.Context) error {
			sent++
			close(sending)
			<-finish
			return errGone
		}
		first := ask(t, board, clock, send)
		<-sending
		synctest.Wait()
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
	})
}

func TestAC94TheStatementGoesOnWhenItsCallerHasGoneAndEachDatabaseHasItsOwn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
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
	})
}
