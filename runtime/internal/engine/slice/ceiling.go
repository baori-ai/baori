package slice

import "time"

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
