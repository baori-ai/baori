package postgres

import (
	"strings"
	"testing"
)

func TestAURLWithNoTLSModeAsksForAVerifiedCertificate(t *testing.T) {
	if got := verified("postgres://ann@db.example/shop"); !strings.Contains(got, "sslmode=verify-full") {
		t.Fatalf("got %s", got)
	}
	for _, kept := range []string{"postgres://ann@db.example/shop?sslmode=disable", "postgres://%zz"} {
		if got := verified(kept); got != kept {
			t.Fatalf("%s became %s", kept, got)
		}
	}
}
