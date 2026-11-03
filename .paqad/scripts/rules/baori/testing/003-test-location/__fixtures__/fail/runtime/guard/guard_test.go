package guard

import "testing"

func TestVersion(t *testing.T) {
	if version != "0.1.0" {
		t.Fatalf("got %q", version)
	}
}
