package brief

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Ticket is a brief as a ticket: the summary and the description in Markdown. The lesson id is in the summary and the
// first line of the description, which is how a search finds the ticket again.
type Ticket struct {
	Summary     string
	Description string
}

// Jira renders the brief for a ticket.
func Jira(b learning.Brief) Ticket {
	head := fmt.Sprintf("Lesson: %s\nAgent: %s %s\n\n", b.Lesson, b.Agent, b.AgentVersion)
	return Ticket{Summary: "[" + b.Lesson + "] " + b.Title, Description: head + sections(b)}
}

// ClaudeCode renders the brief for a developer to paste into Claude Code or download as a file.
func ClaudeCode(b learning.Brief) string {
	var out strings.Builder
	fmt.Fprintf(&out, "# %s\n\nLesson: %s\nAgent: %s %s\n\n", b.Title, b.Lesson, b.Agent, b.AgentVersion)
	fmt.Fprintf(&out, "You are changing the Baori agent %s. Make exactly the change below, run each test case "+
		"under Cases against it, and keep the lesson id in the commit message.\n\n", b.Agent)
	out.WriteString(sections(b))
	return out.String()
}

func sections(b learning.Brief) string {
	var out strings.Builder
	fmt.Fprintf(&out, "## Change\n\n%s\n\n## Why\n\n%s\n\n", b.Change, b.Why)
	out.WriteString("## Evidence\n\n")
	fmt.Fprintf(&out, "- Reason: %s\n- Rationale: %s\n- Runs: %s\n", b.Evidence.Reason, b.Evidence.Rationale,
		strings.Join(b.Evidence.Runs, ", "))
	for _, role := range b.Evidence.Roles {
		fmt.Fprintf(&out, "- Role %s: %d different people\n", role.Role, role.People)
	}
	for _, name := range sortedKeys(b.Evidence.Data) {
		fmt.Fprintf(&out, "- %s: %v\n", name, b.Evidence.Data[name])
	}
	out.WriteString("\n## Acceptance\n\n")
	for _, line := range b.Acceptance {
		fmt.Fprintf(&out, "- [ ] %s\n", line)
	}
	out.WriteString("\n## Cases\n\nEach case is a test: replay the input with the recorded tool answers and compare.\n")
	for _, c := range b.Cases {
		fmt.Fprintf(&out, "\n### Case: run %s (%s)\n\nInput:\n%s\nRecorded tool answers:\n%s\nOutput recorded:\n%s",
			c.Run, c.Sort, block(c.Input), block(c.Answers), block(c.Output))
	}
	return out.String()
}

func block(raw json.RawMessage) string {
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, orNull(raw), "", "  "); err != nil {
		pretty.Reset()
		pretty.Write(raw)
	}
	return "```json\n" + pretty.String() + "\n```\n"
}

func sortedKeys(data map[string]float64) []string {
	names := make([]string, 0, len(data))
	for name := range data {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
