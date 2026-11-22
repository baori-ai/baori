// Package rewrite puts the approved knowledge lessons of one Momo run into a knowledge set together, behind the
// guards on the rewrite. Momo's own step proposes the rewritten learned documents and says which lessons each one
// places; this package never calls a model, it checks the proposal in code against the signatures: only learned
// knowledge is rewritten, never a connected document; every approved lesson is findable in the result; nothing
// present before disappears unless an approved lesson said so; no refused lesson appears; and the proof runs again
// on the result. When every check passes the result goes live at once with no second confirmation. When any check
// fails nothing is lost: the approved lessons are added as plain separate entries and the failed check is reported.
// Every write goes through the hooks layer, so it is a version with one-step undo, and the approver gets a summary
// of where each lesson went.
package rewrite

import (
	"fmt"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// The checks of the rewrite, as lesson.rewrite_failed names them.
const (
	CheckConnected = "connected-document"
	CheckFindable  = "lesson-findable"
	CheckDropped   = "nothing-dropped"
	CheckRefused   = "refused-lesson"
	CheckProof     = "proof"
)

// Entry is one entry of a knowledge set before the rewrite: its document id, its text and whether it is learned.
type Entry struct {
	ID      string
	Text    string
	Learned bool
}

// Doc is one learned document the rewrite proposes, whole, and the lessons it places.
type Doc struct {
	ID      string   `json:"id"`
	Text    string   `json:"text"`
	Lessons []string `json:"lessons"`
}

// Removal is a learned entry the rewrite takes away, and the approved lesson that said so.
type Removal struct {
	Entry  string `json:"entry"`
	Lesson string `json:"lesson"`
}

// Proposal is a rewrite of one knowledge set's learned entries.
type Proposal struct {
	Set       string    `json:"set"`
	Documents []Doc     `json:"documents"`
	Removes   []Removal `json:"removes,omitempty"`
}

// Failure is a check of the rewrite that failed, with what failed it.
type Failure struct {
	Check  string
	Detail string
}

func (f *Failure) Error() string {
	return fmt.Sprintf("the rewrite failed the %s check: %s", f.Check, f.Detail)
}

// Signed is what the person signed: the approved lessons and the refused lessons of the run.
type Signed struct {
	Approved []learning.Lesson
	Refused  []learning.Lesson
}

// Check runs the guards that are code over the proposal, the set as it was and the signatures, and gives the first
// that fails, or nil.
func Check(p Proposal, before []Entry, s Signed) *Failure {
	result := resultOf(p, before)
	for _, guard := range []func() *Failure{
		func() *Failure { return onlyLearned(p, before) },
		func() *Failure { return findable(result, s.Approved) },
		func() *Failure { return nothingDropped(p, before, result, s.Approved) },
		func() *Failure { return noneRefused(p, result, s.Refused) },
	} {
		if failed := guard(); failed != nil {
			return failed
		}
	}
	return nil
}

func normal(text string) string {
	return strings.TrimRight(strings.ToLower(strings.Join(strings.Fields(text), " ")), ".!?")
}

func resultOf(p Proposal, before []Entry) []string {
	removed := map[string]bool{}
	for _, r := range p.Removes {
		removed[r.Entry] = true
	}
	written := map[string]bool{}
	texts := []string{}
	for _, d := range p.Documents {
		written[d.ID] = true
		texts = append(texts, normal(d.Text))
	}
	for _, e := range before {
		if !written[e.ID] && !removed[e.ID] {
			texts = append(texts, normal(e.Text))
		}
	}
	return texts
}

func present(result []string, text string) bool {
	wanted := normal(text)
	return wanted != "" && slices.ContainsFunc(result, func(t string) bool { return strings.Contains(t, wanted) })
}

func onlyLearned(p Proposal, before []Entry) *Failure {
	connected := map[string]bool{}
	for _, e := range before {
		connected[e.ID] = !e.Learned
	}
	for _, d := range p.Documents {
		if connected[d.ID] {
			return &Failure{Check: CheckConnected, Detail: "document " + d.ID + " is a connected document"}
		}
	}
	for _, r := range p.Removes {
		if connected[r.Entry] {
			return &Failure{Check: CheckConnected, Detail: "document " + r.Entry + " is a connected document"}
		}
	}
	return nil
}

func findable(result []string, approved []learning.Lesson) *Failure {
	for _, l := range approved {
		if !present(result, l.Text) {
			return &Failure{Check: CheckFindable, Detail: "lesson " + l.ID + " is not in the result"}
		}
	}
	return nil
}

func nothingDropped(p Proposal, before []Entry, result []string, approved []learning.Lesson) *Failure {
	said := map[string]bool{}
	for _, r := range p.Removes {
		said[r.Entry] = slices.ContainsFunc(approved, func(l learning.Lesson) bool { return l.ID == r.Lesson })
	}
	for _, e := range before {
		if e.Learned && !said[e.ID] && !present(result, e.Text) {
			return &Failure{Check: CheckDropped, Detail: "entry " + e.ID + " disappeared and no approved lesson said so"}
		}
	}
	return nil
}

func noneRefused(p Proposal, result []string, refused []learning.Lesson) *Failure {
	for _, l := range refused {
		claimed := slices.ContainsFunc(p.Documents, func(d Doc) bool { return slices.Contains(d.Lessons, l.ID) })
		if claimed || present(result, l.Text) {
			return &Failure{Check: CheckRefused, Detail: "refused lesson " + l.ID + " appears in the result"}
		}
	}
	return nil
}
