package apply

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/rewrite"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// fieldLesson is the lesson field of the lesson events.
const fieldLesson = "lesson"

// DefaultField is the field of a memory record a memory lesson writes when its target names none.
const DefaultField = "learned"

func (r *run) knowledge(ctx context.Context, approved []answered) {
	sets, order := map[string][]answered{}, []string{}
	for _, a := range approved {
		if _, seen := sets[a.lesson.Target]; !seen {
			order = append(order, a.lesson.Target)
		}
		sets[a.lesson.Target] = append(sets[a.lesson.Target], a)
	}
	for _, set := range order {
		r.set(ctx, set, sets[set])
	}
}

func (r *run) set(ctx context.Context, set string, approved []answered) {
	req := rewrite.Request{
		Tenant: r.req.Tenant, Set: set, Run: r.req.Run, Approvers: map[string]string{},
		Signed: rewrite.Signed{Refused: r.refused}, Proposal: r.proposalOf(set),
	}
	for _, a := range approved {
		req.Signed.Approved = append(req.Signed.Approved, a.lesson)
		req.Approvers[a.lesson.ID] = a.approver
	}
	summary, err := r.d.Rewriter.Write(ctx, req)
	if err != nil {
		r.failed(fmt.Errorf("writing knowledge set %s: %w", set, err))
	}
	r.result.Sets = append(r.result.Sets, summary)
	r.result.Failed = append(r.result.Failed, summary.Failed...)
	r.applied(ctx, summary.Placed)
}

func (r *run) proposalOf(set string) *rewrite.Proposal {
	for _, p := range r.req.Rewrites {
		if p.Set == set {
			return &p
		}
	}
	return nil
}

// applied moves each placed lesson to applied and reports where it went, once: a lesson another answer applied
// already is not reported again.
func (r *run) applied(ctx context.Context, placed []rewrite.Placed) {
	byLesson, order := map[string][]map[string]any{}, []string{}
	for _, p := range placed {
		if _, seen := byLesson[p.Lesson]; !seen {
			order = append(order, p.Lesson)
		}
		byLesson[p.Lesson] = append(byLesson[p.Lesson], map[string]any{
			fieldLesson: p.Lesson, "entry": p.Entry, "version": p.Version,
		})
	}
	for _, lesson := range order {
		moved, err := r.d.Lessons.SetState(ctx, r.req.Tenant, lesson, learning.StateApproved, learning.StateApplied)
		r.keep(err, "marking lesson %s applied", lesson)
		if moved {
			r.emit(ctx, events.Custom(events.NameLessonApplied, map[string]any{
				fieldLesson: lesson, "placed": byLesson[lesson],
			}), lesson)
		}
	}
}

func (r *run) emit(ctx context.Context, e events.Event, lesson string) {
	r.keep(r.d.Events.Emit(ctx, r.req.Run, e), "reporting lesson %s", lesson)
}

func (r *run) memory(ctx context.Context, approved []answered) {
	for _, a := range approved {
		placed, err := r.record(ctx, a)
		if err != nil {
			r.result.Failed = append(r.result.Failed, rewrite.Unplaced{Lesson: a.lesson.ID, Error: err.Error()})
			continue
		}
		r.result.Memory = append(r.result.Memory, placed)
		r.applied(ctx, []rewrite.Placed{placed})
	}
}

// keyOf reads a memory lesson's target, memory|subjectKind|subjectDigest with an optional |field.
func keyOf(tenant, target string) (memwire.Key, string, error) {
	parts := strings.Split(target, "|")
	if len(parts) < 3 || len(parts) > 4 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return memwire.Key{}, "", fmt.Errorf("memory lesson target %q is not memory|subjectKind|subjectDigest", target)
	}
	field := DefaultField
	if len(parts) == 4 && parts[3] != "" {
		field = parts[3]
	}
	return memwire.Key{Tenant: tenant, Memory: parts[0], SubjectKind: parts[1], SubjectDigest: parts[2]}, field, nil
}

func (r *run) record(ctx context.Context, a answered) (rewrite.Placed, error) {
	key, field, err := keyOf(r.req.Tenant, a.lesson.Target)
	if err != nil {
		return rewrite.Placed{}, err
	}
	held, _, err := r.d.Layer.Get(ctx, key)
	if err != nil {
		return rewrite.Placed{}, fmt.Errorf("reading the record of lesson %s: %w", a.lesson.ID, err)
	}
	fields := maps.Clone(held.Body.Fields)
	if fields == nil {
		fields = map[string]any{}
	}
	fields[field] = a.lesson.Text
	put := memwire.Put{Key: key, Expected: held.Version, Body: memwire.Body{Fields: fields, Envelope: memwire.Envelope{
		Written: r.d.Now(), Run: r.req.Run, Agent: a.lesson.Agent, AgentVersion: a.lesson.AgentVersion,
	}}}
	stored, err := r.d.Layer.Put(ctx, put, provenanceOf(r.req.Run, a))
	if err == nil && stored.Outcome != memwire.OutcomeStored {
		err = hooks.ErrConflict
	}
	if err != nil {
		return rewrite.Placed{}, fmt.Errorf("writing the record of lesson %s: %w", a.lesson.ID, err)
	}
	ref := hooks.EntryRef{
		Tenant: key.Tenant, Family: hooks.FamilyMemory, Set: key.Memory,
		Entry: hooks.MemoryEntry(key.Memory, key.SubjectKind, key.SubjectDigest),
	}
	live, err := r.d.Layer.Approve(ctx, ref, a.approver)
	if err != nil {
		return rewrite.Placed{}, fmt.Errorf("making the record of lesson %s live: %w", a.lesson.ID, err)
	}
	return rewrite.Placed{
		Lesson: a.lesson.ID, Set: key.Memory, Document: ref.Entry, Entry: ref.ID(),
		Version: live.Version,
	}, nil
}

func provenanceOf(run string, a answered) hooks.Provenance {
	return hooks.Provenance{
		Origin: hooks.OriginLearned, State: hooks.StateWaiting, Run: run, Agent: a.lesson.Agent,
		AgentVersion: a.lesson.AgentVersion, Lesson: a.lesson.ID, ApprovedBy: a.approver,
		Evidence: a.lesson.Evidence.Runs,
	}
}
