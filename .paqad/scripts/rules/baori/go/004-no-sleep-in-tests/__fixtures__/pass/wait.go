package wait

import "time"

// Pause sleeps outside a test, which this rule does not cover.
func Pause(d time.Duration) {
	time.Sleep(d)
}
