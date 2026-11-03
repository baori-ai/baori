package store

import "testing"

func TestPutSlow(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
}
