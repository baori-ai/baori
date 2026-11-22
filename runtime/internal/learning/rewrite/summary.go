package rewrite

import (
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Placed is where one lesson went: its set, its document, the entry id and the version that holds it, and whether
// it went in as a plain separate entry.
type Placed struct {
	Lesson   string `json:"lesson"`
	Set      string `json:"set"`
	Document string `json:"document"`
	Entry    string `json:"entry"`
	Version  int    `json:"version"`
	Plain    bool   `json:"plain,omitempty"`
}

// Unplaced is a lesson whose write failed: its entry stays waiting and unreadable, and apply may retry it.
type Unplaced struct {
	Lesson string `json:"lesson"`
	Error  string `json:"error"`
}

// Proved is the proof of one lesson run again on the rewritten result.
type Proved struct {
	Lesson string `json:"lesson"`
	Passed bool   `json:"passed"`
	Diff   string `json:"diff,omitempty"`
}

// Summary is what the approver gets for one set: whether the rewrite went in, the check that failed it, the proofs
// run again on the result, where each lesson went, what was taken away and which lessons failed to be written.
type Summary struct {
	Set       string     `json:"set"`
	Rewritten bool       `json:"rewritten"`
	Check     string     `json:"check,omitempty"`
	Detail    string     `json:"detail,omitempty"`
	Proofs    []Proved   `json:"proofs,omitempty"`
	Placed    []Placed   `json:"placed"`
	Removed   []Placed   `json:"removed,omitempty"`
	Failed    []Unplaced `json:"failed,omitempty"`
}

func (s *Summary) fail(lessons []learning.Lesson, err error) {
	for _, l := range lessons {
		s.Failed = append(s.Failed, Unplaced{Lesson: l.ID, Error: err.Error()})
	}
}

func (s *Summary) place(w written, version int) {
	for _, l := range w.lessons {
		s.Placed = append(s.Placed, Placed{
			Lesson: l.ID, Set: w.ref.Set, Document: w.doc.ID, Entry: w.ref.ID(), Version: version,
			Plain: !s.Rewritten,
		})
	}
}

// Text gives the summary as lines a person reads: where each lesson went, then what failed.
func (s Summary) Text() string {
	lines := []string{}
	if s.Rewritten {
		lines = append(lines, fmt.Sprintf("Knowledge set %s was rewritten and the proof ran again on the result.", s.Set))
	} else {
		lines = append(lines, fmt.Sprintf("The rewrite of knowledge set %s failed the %s check, so the lessons "+
			"were added as plain separate entries.", s.Set, s.Check))
	}
	for _, p := range s.Placed {
		lines = append(lines, fmt.Sprintf("Lesson %s went into %s/%s, version %d.", p.Lesson, p.Set, p.Document, p.Version))
	}
	for _, p := range s.Removed {
		lines = append(lines, fmt.Sprintf("Lesson %s took away %s/%s.", p.Lesson, p.Set, p.Document))
	}
	for _, f := range s.Failed {
		lines = append(lines, fmt.Sprintf("Lesson %s was not written and waits to be tried again: %s.", f.Lesson, f.Error))
	}
	return strings.Join(lines, "\n")
}
