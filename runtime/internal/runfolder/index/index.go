// Package index writes a run's INDEX.md from the run database only (section 7, B20): a short header with the goal,
// where the run stands and what is open, then one line per item, sorted by step. A step with more items than the cap
// gets its own index in its folder, and the top index never passes the cap.
package index

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Cap is the most lines the top index holds, and the most items a step lists there before it gets its own index
// (Q-B20-c).
const Cap = 200

// Name is the file name of an index.
const Name = "INDEX.md"

// Header is what a person reads first: the run's goal, where it stands and what is open.
type Header struct {
	Goal   string
	Stands string
	Open   []string
	// Notes says the agent keeps its own NOTES.md beside the index.
	Notes bool
}

// Item is one working file of the run, as the run database knows it.
type Item struct {
	What    string
	Step    string
	Status  string
	Size    int64
	Summary string
	Path    string
}

// Build gives every index of the run by its name in the run's folder: INDEX.md, and <step>/INDEX.md for each step
// over the cap.
func Build(h Header, items []Item) map[string][]byte {
	sorted := slices.Clone(items)
	slices.SortStableFunc(sorted, func(a, b Item) int {
		return cmp.Or(cmp.Compare(a.Step, b.Step), cmp.Compare(a.Path, b.Path))
	})
	steps := byStep(sorted)
	top := headerLines(h)
	files := map[string][]byte{}
	for _, step := range steps {
		if len(step.items) > Cap || len(top)+len(step.items)+1 > Cap {
			files[step.name+"/"+Name] = render(append(stepHeader(step), itemLines(step.items, step.name+"/")...))
			top = append(top, fmt.Sprintf("- %s: %d items, listed in [%s/%s](%s/%s)",
				step.name, len(step.items), step.name, Name, step.name, Name))
			continue
		}
		top = append(top, "## "+step.name)
		top = append(top, itemLines(step.items, "")...)
	}
	files[Name] = render(capped(top))
	return files
}

type stepItems struct {
	name  string
	items []Item
}

func byStep(sorted []Item) []stepItems {
	found := []stepItems{}
	for _, item := range sorted {
		if n := len(found); n > 0 && found[n-1].name == item.Step {
			found[n-1].items = append(found[n-1].items, item)
			continue
		}
		found = append(found, stepItems{name: item.Step, items: []Item{item}})
	}
	return found
}

func capped(lines []string) []string {
	if len(lines) <= Cap {
		return lines
	}
	kept := slices.Clone(lines[:Cap-1])
	left := fmt.Sprintf("- %d more lines are left out; each step's folder holds its own files", len(lines)-Cap+1)
	return append(kept, left)
}

func render(lines []string) []byte {
	return []byte(strings.Join(lines, "\n") + "\n")
}
