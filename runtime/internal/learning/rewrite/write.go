package rewrite

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/replay"
)

// Source is the source of every learned document a rewrite writes.
const Source = "learned"

// PlainPrefix starts the document id of a lesson added as a plain separate entry.
const PlainPrefix = "lesson-"

// Prover runs the proof of one lesson again with a candidate in place.
type Prover interface {
	Prove(ctx context.Context, tenant string, l learning.Lesson, c replay.Candidate) (learning.Proof, error)
}

// Reader gives every entry of a knowledge set as it is now, learned and connected.
type Reader interface {
	Entries(ctx context.Context, tenant, set string) ([]Entry, error)
}

// Emitter adds an event to a run's history.
type Emitter interface {
	Emit(ctx context.Context, run string, e events.Event) error
}

// Rewriter writes the approved knowledge lessons of one run into one set together, and reports a failed rewrite on
// the run as lesson.rewrite_failed, once per approved lesson.
type Rewriter struct {
	Layer  hooks.Layer
	Reader Reader
	Proofs Prover
	Events Emitter
}

// Request is one set's approved lessons, the refused lessons of the run and Momo's proposed rewrite, if any. With no
// proposal the lessons go in as plain entries without a rewrite.
type Request struct {
	Tenant string
	Set    string
	Run    string
	// Approvers is the person who approved each lesson, by lesson id.
	Approvers map[string]string
	Signed    Signed
	Proposal  *Proposal
}

// Write checks the rewrite, writes the result or the plain entries as waiting versions and then makes them live, and
// gives the summary of where each lesson went. A lesson whose write or approval failed is in the summary's failed
// list, its entry still waiting; it is never placed.
func (r Rewriter) Write(ctx context.Context, req Request) (Summary, error) {
	before, err := r.Reader.Entries(ctx, req.Tenant, req.Set)
	if err != nil {
		return Summary{}, fmt.Errorf("reading knowledge set %s: %w", req.Set, err)
	}
	j := &job{r: r, req: req, summary: Summary{Set: req.Set}}
	docs, failed := j.checked(ctx, before)
	if failed == nil {
		j.summary.Rewritten = true
		j.place(ctx, docs)
		return j.summary, nil
	}
	j.summary.Check, j.summary.Detail = failed.Check, failed.Detail
	j.place(ctx, plainDocs(req.Signed.Approved))
	return j.summary, j.report(ctx, failed)
}

func (j *job) report(ctx context.Context, failed *Failure) error {
	reported := []error{}
	for _, l := range j.req.Signed.Approved {
		e := events.Custom(events.NameLessonRewriteFailed, map[string]any{"lesson": l.ID, "check": failed.Check})
		if err := j.r.Events.Emit(ctx, j.req.Run, e); err != nil {
			reported = append(reported, fmt.Errorf("reporting the failed rewrite of %s: %w", l.ID, err))
		}
	}
	return errors.Join(reported...)
}

// job is one Write: the request and the summary it fills.
type job struct {
	r       Rewriter
	req     Request
	summary Summary
}

func (j *job) checked(ctx context.Context, before []Entry) ([]Doc, *Failure) {
	req := j.req
	if req.Proposal == nil {
		return nil, &Failure{Check: CheckFindable, Detail: "no rewrite was proposed"}
	}
	if failed := Check(*req.Proposal, before, req.Signed); failed != nil {
		return nil, failed
	}
	candidate := candidateOf(req.Set, req.Proposal.Documents)
	for _, l := range req.Signed.Approved {
		proof, err := j.r.Proofs.Prove(ctx, req.Tenant, l, candidate)
		if err != nil {
			return nil, &Failure{Check: CheckProof, Detail: "lesson " + l.ID + ": " + err.Error()}
		}
		j.summary.Proofs = append(j.summary.Proofs, Proved{Lesson: l.ID, Passed: proof.Passed, Diff: proof.Diff})
		if !proof.Passed {
			return nil, &Failure{Check: CheckProof, Detail: "the proof of lesson " + l.ID + " did not pass on the result"}
		}
	}
	return req.Proposal.Documents, nil
}

func plainDocs(approved []learning.Lesson) []Doc {
	docs := make([]Doc, 0, len(approved))
	for _, l := range approved {
		docs = append(docs, Doc{ID: PlainPrefix + l.ID, Text: l.Text, Lessons: []string{l.ID}})
	}
	return docs
}

func documentOf(set string, d Doc) kwire.Document {
	return kwire.Document{
		Set: set, Source: Source, Document: d.ID,
		Passages: []kwire.Passage{{Text: d.Text, Address: d.ID, Document: d.ID, Source: kwire.PassageSource{Name: Source}}},
	}
}

func candidateOf(set string, docs []Doc) replay.Candidate {
	c := replay.Candidate{}
	for _, d := range docs {
		c.Knowledge = append(c.Knowledge, documentOf(set, d))
	}
	return c
}

func lessonsOf(d Doc, approved []learning.Lesson) []learning.Lesson {
	text := normal(d.Text)
	return slices.DeleteFunc(slices.Clone(approved), func(l learning.Lesson) bool {
		return !slices.Contains(d.Lessons, l.ID) && !strings.Contains(text, normal(l.Text))
	})
}

func provenanceOf(req Request, placed []learning.Lesson) hooks.Provenance {
	p := hooks.Provenance{Origin: hooks.OriginLearned, State: hooks.StateWaiting, Run: req.Run}
	if len(placed) > 0 {
		p.Lesson, p.Agent, p.AgentVersion = placed[0].ID, placed[0].Agent, placed[0].AgentVersion
		p.ApprovedBy = req.Approvers[placed[0].ID]
	}
	for _, l := range placed {
		p.Evidence = append(p.Evidence, l.Evidence.Runs...)
	}
	return p
}

func approverOf(req Request, placed []learning.Lesson) string {
	if len(placed) == 0 {
		return ""
	}
	return req.Approvers[placed[0].ID]
}

type written struct {
	ref     hooks.EntryRef
	doc     Doc
	lessons []learning.Lesson
}

func (j *job) place(ctx context.Context, docs []Doc) {
	req := j.req
	held := []written{}
	for _, d := range docs {
		lessons := lessonsOf(d, req.Signed.Approved)
		ref := hooks.EntryRef{Tenant: req.Tenant, Family: hooks.FamilyKnowledge, Set: req.Set, Entry: d.ID}
		_, err := j.r.Layer.StoreLearned(ctx, req.Tenant, documentOf(req.Set, d), provenanceOf(req, lessons))
		if err != nil {
			j.summary.fail(lessons, err)
			continue
		}
		held = append(held, written{ref: ref, doc: d, lessons: lessons})
	}
	for _, w := range held {
		version, err := j.r.Layer.Approve(ctx, w.ref, approverOf(req, w.lessons))
		if err != nil {
			j.summary.fail(w.lessons, err)
			continue
		}
		j.summary.place(w, version.Version)
	}
	j.remove(ctx)
}

func (j *job) remove(ctx context.Context) {
	req := j.req
	if !j.summary.Rewritten {
		return
	}
	for _, rm := range req.Proposal.Removes {
		ref := hooks.EntryRef{Tenant: req.Tenant, Family: hooks.FamilyKnowledge, Set: req.Set, Entry: rm.Entry}
		version, err := j.r.Layer.SwitchOff(ctx, ref, req.Approvers[rm.Lesson])
		if err != nil && !errors.Is(err, hooks.ErrNoEntry) {
			j.summary.Failed = append(j.summary.Failed, Unplaced{Lesson: rm.Lesson, Error: err.Error()})
			continue
		}
		j.summary.Removed = append(j.summary.Removed, Placed{
			Lesson: rm.Lesson, Set: req.Set, Document: rm.Entry, Entry: ref.ID(), Version: version.Version,
		})
	}
}
