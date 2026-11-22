package dataapi_test

import (
	"os"
	"strings"
	"testing"
)

// @obligation AC-3
// TestDataAPIVersion14ProofIsPinned holds the Data API store on the Postgres steps list that carries version 14, and
// pins the layer 2 proof TestDataAPIConformanceCoversVersion14, which runs under dockerproofs against local-data-api.
func TestDataAPIVersion14ProofIsPinned(t *testing.T) {
	steps, err := os.ReadFile("../postgres/ddl.go")
	if err != nil || !strings.Contains(string(steps), `learntable.Version14Steps("BIGINT")`) {
		t.Errorf("the Postgres steps list does not carry version 14: %v", err)
	}
	open, err := os.ReadFile("dataapi.go")
	if err != nil || !strings.Contains(string(open), "postgres.") {
		t.Errorf("the Data API store no longer takes the Postgres steps: %v", err)
	}
	proof, err := os.ReadFile("conformance_test.go")
	if err != nil || !strings.Contains(string(proof), "func TestDataAPIConformanceCoversVersion14(") {
		t.Errorf("the layer 2 proof of version 14 on the Data API store is gone: %v", err)
	}
}
