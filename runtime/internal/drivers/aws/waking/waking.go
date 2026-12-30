// Package waking keeps which run databases were asked to wake, so many asks at once send one statement. A location
// gate builds a driver for each call, so what was asked must outlive the driver: the connector keeps one Board.
package waking

import (
	"context"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

const (
	// AnswerWithin is how long an ask waits for the database before it says that it is waking. It leaves the rest of
	// the 5 seconds an answer may take to the gate.
	AnswerWithin = 4 * time.Second
	// Quiet is how long after an ask another one sends nothing.
	Quiet = time.Minute
)

// Board holds the last ask of each run database. The zero Board is ready to use.
type Board struct {
	mu   sync.Mutex
	asks map[string]*ask
}

// ask is one statement on its way: when it was sent, and how it ended once ended is closed.
type ask struct {
	at    time.Time
	ended chan struct{}
	err   error
}

func (a *ask) over() bool {
	select {
	case <-a.ended:
		return true
	default:
		return false
	}
}

// Wake sends one statement to the database named, unless one is on its way or was sent less than Quiet ago, and says
// whether the database answered. It waits at most AnswerWithin; the statement goes on after that, and after its
// caller has gone. A statement that fails while its callers still wait is forgotten, so the next ask sends again.
func (b *Board) Wake(
	ctx context.Context, clock scheduler.Clock, database string, send func(context.Context) error,
) (bool, error) {
	held, first := b.join(database, clock.Now())
	if first {
		go b.run(context.WithoutCancel(ctx), clock, database, held, send)
	}
	waiting, stop := context.WithCancel(ctx)
	defer stop()
	late := make(chan struct{})
	go func() {
		defer close(late)
		_ = clock.Sleep(waiting, AnswerWithin)
	}()
	select {
	case <-held.ended:
		return held.err == nil, held.err
	case <-late:
		return false, ctx.Err()
	}
}

func (b *Board) join(database string, now time.Time) (*ask, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if held := b.asks[database]; held != nil && (!held.over() || now.Sub(held.at) < Quiet) {
		return held, false
	}
	if b.asks == nil {
		b.asks = map[string]*ask{}
	}
	held := &ask{at: now, ended: make(chan struct{})}
	b.asks[database] = held
	return held, true
}

func (b *Board) run(
	ctx context.Context, clock scheduler.Clock, database string, held *ask, send func(context.Context) error,
) {
	err := send(ctx)
	b.mu.Lock()
	defer b.mu.Unlock()
	held.err = err
	if err != nil && clock.Now().Sub(held.at) < AnswerWithin {
		delete(b.asks, database)
	}
	close(held.ended)
}
