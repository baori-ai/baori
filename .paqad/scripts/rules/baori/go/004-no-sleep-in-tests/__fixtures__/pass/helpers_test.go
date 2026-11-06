package wait

import (
	"testing"
	"testing/synctest"
)

func inBubble(t *testing.T, body func()) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		body()
	})
}
