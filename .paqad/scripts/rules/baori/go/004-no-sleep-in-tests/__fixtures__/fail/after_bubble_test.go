package wait

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestSleepAfterTheBubbleCloses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		t.Log("inside")
	})
	time.Sleep(time.Second)
}
