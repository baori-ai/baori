package wait

import (
	"testing"
	"testing/synctest"
	"time"
)

type runner struct{}

func (runner) inBubble(body func()) { body() }

func wrapped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {})
}

func TestSleepInAMethodNamedLikeAHelper(t *testing.T) {
	runner{}.wrapped(func() {
		time.Sleep(time.Second)
	})
}
