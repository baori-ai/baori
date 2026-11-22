// Package lessons makes Momo's lessons in code and refuses the ones that must never exist: a lesson is checked before
// it is kept, so a refused lesson leaves no row. It never names, counts or ranks a person (ErrNamesAPerson), never
// widens a permission or a budget or lowers a threshold (ErrWidens), is never proposed again once a person refused it
// (ErrRefusedBefore, by its evidence fingerprint) and never opens a second proposal for one that is still open
// (ErrOpenProposal, held by the store). A lesson carries evidence and a confidence worked out in code. Drafts come
// from a scan's issues by templates that use codes, step paths and counts only, so no run content reaches a lesson.
package lessons

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// NameSource gives the names of the people who took part in runs, so a lesson that quotes one is refused. It is
// asked, never kept, and nothing it gives leaves this package.
type NameSource interface {
	Names(ctx context.Context, tenant string, runs []string) ([]string, error)
}

// Proposer makes lessons.
type Proposer struct {
	Store learning.LessonStore
	Names NameSource
	Clock func() time.Time
	IDs   func() string
	// Proposed is told of each lesson once it is kept, and gives the lesson as it left it: the guard opens its
	// approval in the one inbox there. A failure is Propose's failure.
	Proposed func(ctx context.Context, tenant string, l learning.Lesson) (learning.Lesson, error)
}

// Propose checks a lesson and keeps it as proposed. It fills in the id, the fingerprint, the confidence when none is
// given and the times; a lesson refused by a check leaves nothing behind.
func (p *Proposer) Propose(ctx context.Context, tenant string, l learning.Lesson) (learning.Lesson, error) {
	var known []string
	if p.Names != nil {
		var err error
		if known, err = p.Names.Names(ctx, tenant, l.Evidence.Runs); err != nil {
			return learning.Lesson{}, fmt.Errorf("reading who took part in the evidence runs: %w", err)
		}
	}
	if err := Check(l, known); err != nil {
		return learning.Lesson{}, err
	}
	l.Fingerprint = Fingerprint(l)
	refused, err := p.Store.Refused(ctx, tenant, l.Fingerprint)
	if err != nil {
		return learning.Lesson{}, fmt.Errorf("reading the refused lessons: %w", err)
	}
	if refused {
		return learning.Lesson{}, fmt.Errorf("%w: fingerprint %s", learning.ErrRefusedBefore, l.Fingerprint)
	}
	now := p.Clock()
	l.ID, l.State, l.Created, l.Updated = p.id(), learning.StateProposed, now, now
	if l.Confidence <= 0 {
		l.Confidence = Confidence(len(l.Evidence.Runs), 1)
	}
	if err := p.Store.Save(ctx, tenant, l); err != nil {
		return learning.Lesson{}, err
	}
	if p.Proposed != nil {
		return p.Proposed(ctx, tenant, l)
	}
	return l, nil
}

func (p *Proposer) id() string {
	if p.IDs != nil {
		return p.IDs()
	}
	return NewID(p.Clock())
}

// Words reduces a statement to its lowercase words, so a lesson written twice with other spacing or capitals is one.
func Words(text string) string {
	return strings.Join(strings.Fields(strings.ToLower(text)), " ")
}
