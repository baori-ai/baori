package wait

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestSleepInsideTheBubble(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Second)
	})
}
