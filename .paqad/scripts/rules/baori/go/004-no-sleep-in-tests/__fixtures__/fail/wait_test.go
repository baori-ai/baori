package wait

import (
	"testing"
	"time"
)

func TestWaitEnds(t *testing.T) {
	go Pause(10 * time.Millisecond)
	time.Sleep(50 * time.Millisecond)
}
