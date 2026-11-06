package wait

import (
	"testing"
	"time"
)

func TestSleepInsideAHelperBubble(t *testing.T) {
	inBubble(t, func() {
		go func() {
			time.Sleep(time.Second)
		}()
	})
}
