package mailtext

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// Approval is what an approval email says. By default it carries no business details, because email is forwarded,
// archived and scanned: it names the agent and the environment, the confirm link, when the link expires and the
// runtime address that sent it. Details, switched on by the customer, add the approval's title and the values it shows.
type Approval struct {
	Agent       string
	Environment string
	Runtime     string
	Link        string
	Expires     time.Time
	Details     bool
	Title       string
	Shows       map[string]any
}

// where names the agent, and its environment when it has one.
func where(agent, environment string) string {
	if environment == "" {
		return agent
	}
	return agent + ", " + environment
}

// ApprovalText writes the subject and plain text body of an approval email. The link only opens the confirm page;
// the email itself never answers and carries no answer button.
func ApprovalText(a Approval) (string, string) {
	subject := "An approval is waiting in " + where(a.Agent, a.Environment)
	lines := []string{subject + "."}
	if a.Details {
		lines = append(lines, "", "It asks: "+a.Title)
		for _, name := range slices.Sorted(maps.Keys(a.Shows)) {
			lines = append(lines, fmt.Sprintf("%s: %v", name, a.Shows[name]))
		}
	}
	lines = append(lines,
		"",
		"Open the link to see the approval and answer it on the confirm page. Opening the link answers nothing.",
		"",
		a.Link,
		"",
		"The link works once and expires on "+a.Expires.UTC().Format("2 January 2006 at 15:04 UTC")+".",
		"It was sent by your runtime at "+a.Runtime+". Check that the page you open is on that address.",
	)
	return subject, strings.Join(lines, "\n") + "\n"
}

// HandOver is what the email to one person of a team says when a run was handed to that team. It carries no business
// details: it names the agent and the environment and links to the run in the console.
type HandOver struct {
	Agent       string
	Environment string
	Runtime     string
	Link        string
}

// HandOverText writes the subject and plain text body of a hand-over email.
func HandOverText(h HandOver) (string, string) {
	subject := "A run was handed to your team in " + where(h.Agent, h.Environment)
	return subject, strings.Join([]string{
		subject + ".", "", "Open the run in the console to see why and go on from there.", "", h.Link, "",
		"It was sent by your runtime at " + h.Runtime + ". Check that the page you open is on that address.",
	}, "\n") + "\n"
}
