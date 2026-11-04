package plan_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// siblingRow is one row of the table the compiler's test reads too.
type siblingRow struct {
	Name     string          `json:"name"`
	Steps    json.RawMessage `json:"steps"`
	Sentence string          `json:"sentence"`
}

func siblingRows(t *testing.T) []siblingRow {
	t.Helper()
	data, err := os.ReadFile("testdata/sibling-reads.json")
	if err != nil {
		t.Fatalf("reading the table: %v", err)
	}
	var rows []siblingRow
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatalf("decoding the table: %v", err)
	}
	if len(rows) == 0 {
		t.Fatalf("the table is empty")
	}
	return rows
}

func TestTheSiblingRuleGivesTheSentenceOfEveryRow(t *testing.T) {
	for _, row := range siblingRows(t) {
		t.Run(row.Name, func(t *testing.T) {
			text := `{"plan":1,"agent":"demo","version":"1.0.0","steps":` + string(row.Steps) + `}`
			p, err := plan.Decode(strings.NewReader(text))
			if err != nil {
				t.Fatalf("decoding: %v", err)
			}
			if got := plan.SiblingRead(p); got != row.Sentence {
				t.Errorf("got %q, want %q", got, row.Sentence)
			}
		})
	}
}

func TestTheRefundExampleHasNoSiblingRead(t *testing.T) {
	if got := plan.SiblingRead(decodeExample(t)); got != "" {
		t.Errorf("got %q", got)
	}
}
