package index

import (
	"fmt"
	"strings"
)

// summaryLength is the most characters of an item's summary its line shows.
const summaryLength = 120

func headerLines(h Header) []string {
	open := "nothing"
	if len(h.Open) > 0 {
		open = strings.Join(oneLineAll(h.Open), ", ")
	}
	lines := []string{"# " + oneLine(h.Goal), "", "Where the run stands: " + oneLine(h.Stands), "", "Open: " + open, ""}
	if h.Notes {
		lines = append(lines, "The agent's own notes: [NOTES.md](NOTES.md)", "")
	}
	return lines
}

func stepHeader(step stepItems) []string {
	return []string{"# " + oneLine(step.name), "", fmt.Sprintf("%d items of this step.", len(step.items)), ""}
}

// itemLines gives one line per item: what it is as a link to its path, the step that made it, its status, its size
// and a one-line summary. Paths are given from the index's own folder.
func itemLines(items []Item, under string) []string {
	lines := make([]string, len(items))
	for i, item := range items {
		what := oneLine(item.What)
		if item.Path != "" {
			what = fmt.Sprintf("[%s](%s)", what, strings.TrimPrefix(item.Path, under))
		}
		lines[i] = strings.TrimSpace(fmt.Sprintf("- %s: step %s, %s, %s. %s", what, oneLine(item.Step),
			oneLine(item.Status), size(item.Size), cut(oneLine(item.Summary))))
	}
	return lines
}

func size(bytes int64) string {
	switch {
	case bytes >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(bytes)/(1<<20))
	case bytes >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(bytes)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", bytes)
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func oneLineAll(texts []string) []string {
	out := make([]string, len(texts))
	for i, text := range texts {
		out[i] = oneLine(text)
	}
	return out
}

func cut(text string) string {
	runes := []rune(text)
	if len(runes) <= summaryLength {
		return text
	}
	return string(runes[:summaryLength-3]) + "..."
}
