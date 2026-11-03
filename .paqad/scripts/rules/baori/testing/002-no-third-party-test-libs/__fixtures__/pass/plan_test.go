package plan

import (
	"strings"
	"testing"
)

func TestTitle(t *testing.T) {
	if got := strings.ToUpper("refund"); got != "REFUND" {
		t.Fatalf("got %q", got)
	}
}
