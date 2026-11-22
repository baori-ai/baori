package hooks

import (
	"fmt"
	"slices"
	"strings"

	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// checked is a provenance the layer can stamp: an agent's run, a person on the console naming who wrote, or a learned
// lesson with its evidence and the person who approved it. An unsaid state is the narrower one: approved for a run
// or a person, who write in the open, and waiting for a learned entry.
func checked(p Provenance) (Provenance, error) {
	p.Evidence = slices.Clone(p.Evidence)
	switch p.Origin {
	case OriginRun:
		p.State = stateOr(p.State, StateApproved)
	case OriginPerson:
		if strings.TrimSpace(p.WrittenBy) == "" {
			return Provenance{}, fmt.Errorf("%w: a person's correction names the person who wrote it", ErrProvenance)
		}
		p.State = stateOr(p.State, StateApproved)
	case OriginLearned:
		if strings.TrimSpace(p.Lesson) == "" || len(p.Evidence) == 0 || strings.TrimSpace(p.ApprovedBy) == "" {
			return Provenance{}, fmt.Errorf("%w: a learned entry carries its lesson, its evidence and its approver",
				ErrProvenance)
		}
		p.State = stateOr(p.State, StateWaiting)
	default:
		return Provenance{}, fmt.Errorf("%w: the origin %q is not run, person or learned", ErrProvenance, p.Origin)
	}
	if p.State != StateApproved && p.State != StateWaiting {
		return Provenance{}, fmt.Errorf("%w: the state %q is not approved or waiting", ErrProvenance, p.State)
	}
	return p, nil
}

func stateOr(state, unsaid string) string {
	if state == "" {
		return unsaid
	}
	return state
}

// versioned says whether a write of this origin is kept as a version: every learned or person write is.
func versioned(p Provenance) bool {
	return p.Origin == OriginLearned || p.Origin == OriginPerson
}

// RunProvenance is the provenance of an agent's write in a run.
func RunProvenance(envelope memwire.Envelope) Provenance {
	return Provenance{
		Origin: OriginRun, State: StateApproved, Run: envelope.Run, Agent: envelope.Agent,
		AgentVersion: envelope.AgentVersion,
	}
}

// ProvenanceOf reads the provenance a memory record's envelope carries; no learning block reads as origin run, state
// approved.
func ProvenanceOf(envelope memwire.Envelope) Provenance {
	if envelope.Learning == nil {
		return RunProvenance(envelope)
	}
	l := envelope.Learning
	return Provenance{
		Origin: Origin(l.Origin), State: l.State, Run: envelope.Run, Agent: envelope.Agent,
		AgentVersion: envelope.AgentVersion, WrittenBy: envelope.WrittenBy, Lesson: l.Lesson,
		ApprovedBy: l.ApprovedBy, Evidence: slices.Clone(l.Evidence),
	}
}

// stampedEnvelope is a memory envelope carrying a provenance and the entry version it becomes.
func stampedEnvelope(envelope memwire.Envelope, p Provenance, entryVersion int) memwire.Envelope {
	envelope.Learning = &memwire.Learning{
		State: p.State, Origin: string(p.Origin), Lesson: p.Lesson, Evidence: slices.Clone(p.Evidence),
		ApprovedBy: p.ApprovedBy, EntryVersion: entryVersion,
	}
	envelope.WrittenBy = ""
	if p.Origin == OriginPerson {
		envelope.WrittenBy = p.WrittenBy
	}
	if p.Origin != OriginRun {
		envelope.Run, envelope.Agent, envelope.AgentVersion = p.Run, p.Agent, p.AgentVersion
	}
	return envelope
}

// knowledgeLearning is the learning block of a knowledge document or passage carrying a provenance.
func knowledgeLearning(p Provenance, entryVersion int) *kwire.Learning {
	return &kwire.Learning{
		State: p.State, Origin: string(p.Origin), Lesson: p.Lesson, Evidence: slices.Clone(p.Evidence),
		ApprovedBy: p.ApprovedBy, EntryVersion: entryVersion,
	}
}

// documentProvenance reads the provenance a knowledge document carries; no learning block reads as origin run, state
// approved.
func documentProvenance(doc kwire.Document) Provenance {
	if doc.Learning == nil {
		return Provenance{Origin: OriginRun, State: StateApproved}
	}
	l := doc.Learning
	return Provenance{
		Origin: Origin(l.Origin), State: l.State, Lesson: l.Lesson, ApprovedBy: l.ApprovedBy,
		Evidence: slices.Clone(l.Evidence),
	}
}

// stampedDocument is a knowledge document and each of its passages carrying a provenance and its entry version.
func stampedDocument(doc kwire.Document, p Provenance, entryVersion int) kwire.Document {
	doc.Learning = knowledgeLearning(p, entryVersion)
	passages := slices.Clone(doc.Passages)
	for at := range passages {
		passages[at].Learning = knowledgeLearning(p, entryVersion)
	}
	doc.Passages = passages
	return doc
}
