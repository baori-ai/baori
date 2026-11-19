package slice

import (
	"context"
	"time"
)

// nearPercent is how far through its window a step still running is near the ceiling (Q-B18-a).
const nearPercent = 80

// Window is the time one stretch of work may take: from its start to the ceiling, the earlier of the invocation's end
// and the profile's ceiling after the stretch began.
type Window struct {
	From  time.Time
	Until time.Time
}

// CeilingOf gives the window a step runs in. An invocation with an end counts from the invocation's start; a profile's
// ceiling counts from the stretch's start. False when neither applies, as on a server with no profile, which never
// comes near a ceiling.
func CeilingOf(invocationStart, invocationEnd, stretch time.Time, profile string) (Window, bool) {
	w, found := Window{}, false
	if !invocationEnd.IsZero() {
		w, found = Window{From: invocationStart, Until: invocationEnd}, true
	}
	if p, ok := ProfileNamed(profile); ok && p.Ceiling > 0 {
		own := Window{From: stretch, Until: stretch.Add(p.Ceiling)}
		if !found || own.Until.Before(w.Until) {
			w, found = own, true
		}
	}
	return w, found
}

// Near is when a step still running is near the ceiling: 80 percent of the way through the window.
func (w Window) Near() time.Time {
	return w.From.Add(w.Until.Sub(w.From) * nearPercent / 100)
}

// Clock is the time a watch reads and sleeps on.
type Clock interface {
	Now() time.Time
	Sleep(ctx context.Context, d time.Duration) error
}

// Watch tells, once, the time left in the window when its near point passes while the watch runs. The function it
// gives ends the watch and waits for it to end.
func (w Window) Watch(clock Clock, told func(left time.Duration)) func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if clock.Sleep(ctx, w.Near().Sub(clock.Now())) != nil {
			return
		}
		told(max(0, w.Until.Sub(clock.Now())))
	}()
	return func() {
		cancel()
		<-done
	}
}
