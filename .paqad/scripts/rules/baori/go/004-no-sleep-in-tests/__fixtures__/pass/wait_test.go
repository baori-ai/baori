package wait

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestWaitEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		<-time.After(time.Hour) // the fake clock advances, nothing sleeps
	})
}
