package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readDebt reads one tech-debt entry from the repository docs.
func readDebt(t *testing.T, id string) string {
	t.Helper()
	path := filepath.Join("..", "..", "..", "docs", "instructions", "tech-debt", id+".md")
	body, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("read %s: %v", id, err)
	}
	return string(body)
}

// Branches and groups still run in one process on a server (decisions:2004) and steps inside groups do
// not split for time (decisions:2019). Both entries stay open and name the decision that keeps them open.
//
// @obligation SD-10
func TestAC31BranchAndGroupSplitEntriesStayOpenUnderTheirDecisions(t *testing.T) {
	for _, id := range []string{"TD-01M7RJKX75YT0FHAH0CJG0KV90", "TD-01M7RTMKES728NFX6W0BXQD37J"} {
		body := readDebt(t, id)
		if !strings.Contains(body, `status: "open"`) {
			t.Errorf("%s is not open", id)
		}
		if !strings.Contains(body, "decisions:2004") && !strings.Contains(body, "decisions:2019") {
			t.Errorf("%s cites neither decisions:2004 nor decisions:2019", id)
		}
	}
}
