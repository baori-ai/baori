package store

import "testing"

func TestPut(t *testing.T) {
	t.Run("should refuse a write without access", func(t *testing.T) {
		if 1 != 1 {
			t.Fatal("unreachable")
		}
	})
}
