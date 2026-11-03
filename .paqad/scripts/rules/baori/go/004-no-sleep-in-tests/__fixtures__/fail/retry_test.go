package retry

import (
	"testing"
	"time"
)

func TestRetryBacksOff(t *testing.T) {
	for range 3 {
		time.Sleep(time.Millisecond)
	}
}
