package wait

import (
	"testing"
	"time"
)

func withRetry(t *testing.T, body func()) {
	t.Helper()
	body()
}

func TestSleepInAHelperWithNoBubble(t *testing.T) {
	withRetry(t, func() {
		time.Sleep(time.Second)
	})
}
