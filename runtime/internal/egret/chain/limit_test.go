package chain

import (
	"testing"
	"time"
)

// TestAC4ALimiterSaysWhetherACallerHasAStartLeft proves Left follows the starts of one caller and of the page in the
// window, leaves out the uploads running at once, and takes no start itself.
func TestAC4ALimiterSaysWhetherACallerHasAStartLeft(t *testing.T) {
	at := &clock{now: time.Unix(1_000_000, 0)}
	limiter := &Limiter{PerMinute: 2, InFlight: 2, Clock: at}
	for range 3 {
		failIf(t, !limiter.Left("a"), "got no start left for a caller that started nothing")
	}
	limiter.Take("a")
	failIf(t, !limiter.Left("a"), "got no start left after one of two")
	limiter.Take("a")
	failIf(t, limiter.Left("a"), "got a start left after two of two")
	failIf(t, !limiter.Left("b"), "got no start left for another caller while two uploads run")
	at.now = at.now.Add(limitWindow)
	failIf(t, !limiter.Left("a"), "got no start left a minute later")

	page := &Limiter{PerMinute: 2, PerPage: 1, InFlight: 2, Clock: at}
	failIf(t, !page.Left("a"), "got no start left on a page nobody started on")
	page.Take("a")
	failIf(t, page.Left("b"), "got a start left past the cap of the page")
}
