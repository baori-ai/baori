package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/split"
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

// AC-29 (LW-09): under the OQ11 keep-open ruling parallel branches still run in one process, so split.Branches
// answers continue, and the branch entry stays open citing decisions:2004 and the ruling appended for change
// 01M8H38H04P9R43F3F1S7BHCNW. The group entry is closed by the OQ10 group time split (decisions:2019 narrowed).
func TestAC29BranchesStayInOneProcessUnderOQ11AndTheGroupEntryIsClosedByOQ10(t *testing.T) {
	for _, branches := range []int{1, 2, 16} {
		if got := split.Branches(branches); got.Split {
			t.Errorf("%d branches split: %+v", branches, got)
		}
	}
	branch := readDebt(t, "TD-01M7RJKX75YT0FHAH0CJG0KV90")
	for _, want := range []string{`status: "open"`, "decisions:2004", "2026-11-28", "01M8H38H04P9R43F3F1S7BHCNW OQ11"} {
		if !strings.Contains(branch, want) {
			t.Errorf("the branch entry does not hold %q", want)
		}
	}
	group := readDebt(t, "TD-01M7RTMKES728NFX6W0BXQD37J")
	for _, want := range []string{`status: "closed"`, "decisions:2019", "OQ10", "01M8H38H04P9R43F3F1S7BHCNW"} {
		if !strings.Contains(group, want) {
			t.Errorf("the group entry does not hold %q", want)
		}
	}
}

// Both entries name the decision they were ruled under: the branch entry stays open under decisions:2004, and the
// group entry, closed by OQ10, still cites decisions:2019. The name is kept for the SD-10 proof that runs it.
//
// @obligation SD-10
func TestAC31BranchAndGroupSplitEntriesStayOpenUnderTheirDecisions(t *testing.T) {
	cites := map[string]string{
		"TD-01M7RJKX75YT0FHAH0CJG0KV90": "decisions:2004", "TD-01M7RTMKES728NFX6W0BXQD37J": "decisions:2019",
	}
	for id, cite := range cites {
		if body := readDebt(t, id); !strings.Contains(body, cite) {
			t.Errorf("%s does not cite %s", id, cite)
		}
	}
	if !strings.Contains(readDebt(t, "TD-01M7RJKX75YT0FHAH0CJG0KV90"), `status: "open"`) {
		t.Error("the branch entry is not open")
	}
}
