package wait

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestSleepBeforeTheBubbleOpens(t *testing.T) {
	time.Sleep(time.Second)
	synctest.Test(t, func(t *testing.T) {
		t.Log("inside")
	})
}
