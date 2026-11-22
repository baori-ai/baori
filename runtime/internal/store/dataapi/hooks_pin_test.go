package dataapi_test

import (
	"os"
	"strings"
	"testing"
)

// @obligation AC-31
// TestDataAPIWaitingProofIsPinned holds the Data API store on the shared SQL store whose memory, knowledge and entry
// versions the hooks layer wraps, and pins the layer 2 proof TestDataAPIHidesWaitingEntries, which runs under
// dockerproofs against local-data-api.
func TestDataAPIWaitingProofIsPinned(t *testing.T) {
	open, err := os.ReadFile("dataapi.go")
	if err != nil || !strings.Contains(string(open), "*sqlstore.Store") {
		t.Errorf("the Data API store is no longer the shared SQL store: %v", err)
	}
	proof, err := os.ReadFile("conformance_test.go")
	if err != nil || !strings.Contains(string(proof), "func TestDataAPIHidesWaitingEntries(") ||
		!strings.Contains(string(proof), "hookscheck.HidesWaiting(t, h)") {
		t.Errorf("the layer 2 proof of the hooks on the Data API store is gone: %v", err)
	}
}
