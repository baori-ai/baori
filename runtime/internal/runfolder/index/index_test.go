package index

import (
	"fmt"
	"strings"
	"testing"
)

const golden = `# Check every order shipped this week

Where the run stands: running, 2 of 3 steps done

Open: nothing

## checked
- [order o-1](checked/o-1.json): step checked, done, 2.0 KiB. Shipped on Monday.
- [order o-2](checked/o-2.json): step checked, done, 12 bytes. Late, the carrier lost it.
## gather
- [order list](gather/output.json): step gather, done, 1.5 MiB. 2 orders.
`

const (
	done    = "done"
	checked = "checked"
)

func TestAC11TheIndexIsBuiltFromTheRunDatabaseSortedByStep(t *testing.T) {
	items := []Item{
		{
			What: "order list", Step: "gather", Status: done, Size: 1 << 20 * 3 / 2, Summary: "2 orders.",
			Path: "gather/output.json",
		},
		{
			What: "order o-2", Step: checked, Status: done, Size: 12, Summary: "Late,\nthe carrier  lost it.",
			Path: "checked/o-2.json",
		},
		{
			What: "order o-1", Step: checked, Status: done, Size: 2048, Summary: "Shipped on Monday.",
			Path: "checked/o-1.json",
		},
	}
	files := Build(Header{Goal: "Check every order shipped this week", Stands: "running, 2 of 3 steps done"}, items)
	if len(files) != 1 || string(files[Name]) != golden {
		t.Errorf("the index is\n%s", files[Name])
	}
}

func TestAC12ABigStepGetsItsOwnIndexAndTheTopIndexStaysWithinTheCap(t *testing.T) {
	long := strings.Repeat("long ", 60)
	report := Item{What: "summary", Step: "report", Status: done, Summary: long, Path: "report/out.md"}
	items := []Item{report}
	for i := range 450 {
		item := Item{What: fmt.Sprintf("item %d", i), Step: checked, Status: done, Path: fmt.Sprintf("checked/%04d.json", i)}
		items = append(items, item)
	}
	for i := range 150 {
		item := Item{What: fmt.Sprintf("line %d", i), Step: "lines", Status: done, Path: fmt.Sprintf("lines/%04d.json", i)}
		items = append(items, item)
	}
	files := Build(Header{Goal: "Big", Stands: "running", Open: []string{"approval refund", "ticket o-9"}}, items)
	top := strings.Split(strings.TrimSuffix(string(files[Name]), "\n"), "\n")
	if len(top) > Cap || !strings.Contains(string(files[Name]), "Open: approval refund, ticket o-9") {
		t.Fatalf("the top index has %d lines:\n%s", len(top), files[Name])
	}
	own := string(files["checked/INDEX.md"])
	if strings.Count(own, "\n- [") != 450 || !strings.Contains(own, "- [item 0](0000.json)") {
		t.Errorf("the step index of checked is\n%.300s", own)
	}
	if !strings.Contains(string(files[Name]), "- checked: 450 items, listed in [checked/INDEX.md](checked/INDEX.md)") {
		t.Errorf("the top index does not point at the step index:\n%.600s", files[Name])
	}
	text := string(files[Name])
	if !strings.Contains(text, "- [line 0](lines/0000.json)") || !strings.Contains(text, "...") {
		t.Errorf("a step within the cap is not listed in the top index")
	}
}

func TestAC12ATopIndexOfManyStepsIsCutAtTheCapWithALineSayingSo(t *testing.T) {
	var items []Item
	for i := range 300 {
		step := fmt.Sprintf("s%03d", i)
		items = append(items, Item{What: "x", Step: step, Status: done, Size: 1 << 21, Path: step + "/x.json"})
	}
	files := Build(Header{Goal: "Many"}, items)
	top := strings.Split(strings.TrimSuffix(string(files[Name]), "\n"), "\n")
	const left = "more lines are left out; each step's folder holds its own files"
	if len(top) != Cap || !strings.HasSuffix(top[Cap-1], left) {
		t.Errorf("the top index ends %q after %d lines", top[len(top)-1], len(top))
	}
}
