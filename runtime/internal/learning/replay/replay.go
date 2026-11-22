// Package replay is the proof that travels with a lesson. For a knowledge or memory lesson it runs the case that
// exposed the lesson and the kept good cases again through the engine, with the candidate knowledge or memory in
// place and the tool answers each case recorded as the only tool caller, so no live tool is ever called; it gives
// each case's output before and after and the exact difference. The exposing case passes when its output changed;
// a kept case passes when its output stayed the same. A lesson that changes the agent cannot be replayed before a
// developer builds it, so its cases are attached to its ticket instead.
package replay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/learning"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// KeptCases is how many kept good cases a proof replays, newest first.
const KeptCases = 20

// ErrAgentLesson marks a lesson that changes the agent: it is not replayed, its cases go with its ticket.
var ErrAgentLesson = errors.New("a lesson that changes the agent is not replayed; its cases are attached to its ticket")

// Candidate is the knowledge and memory a replay puts in place: the documents and records as the lessons would
// leave them.
type Candidate struct {
	Knowledge []kwire.Document
	Memory    []memwire.Put
}

// Trial is one case to run again: the agent, the case, the recorded answers as the only tool caller and the
// candidate in place.
type Trial struct {
	Tenant    string
	Agent     string
	Case      learning.Case
	Tools     *Recorded
	Candidate Candidate
}

// Runner runs one trial through the engine and gives the run's output.
type Runner interface {
	Run(ctx context.Context, t Trial) (json.RawMessage, error)
}

// Replayer proves lessons over the cases the case store keeps.
type Replayer struct {
	Runner Runner
	Cases  learning.CaseStore
}

// Replayable says whether a lesson's proof is a replay: true for a knowledge or memory lesson.
func Replayable(l learning.Lesson) bool {
	return l.Kind == learning.KindKnowledge || l.Kind == learning.KindMemory
}

// Prove replays a knowledge or memory lesson with the candidate in place and gives its proof.
func (r Replayer) Prove(ctx context.Context, tenant string, l learning.Lesson, c Candidate) (learning.Proof, error) {
	if !Replayable(l) {
		return learning.Proof{}, fmt.Errorf("%w: %s is a %s lesson", ErrAgentLesson, l.ID, l.Kind)
	}
	exposing, kept, err := r.casesOf(ctx, tenant, l)
	if err != nil {
		return learning.Proof{}, err
	}
	proof := learning.Proof{Passed: true}
	diffs := []string{}
	for _, one := range slices.Concat(exposing, kept) {
		result, diff, err := r.trial(ctx, Trial{Tenant: tenant, Agent: l.Agent, Case: one, Candidate: c})
		if err != nil {
			return learning.Proof{}, err
		}
		diffs = append(diffs, diff)
		if one.Sort == learning.SortExposing {
			result.Passed = diff != ""
			proof.Exposing = append(proof.Exposing, result)
		} else {
			result.Passed = diff == ""
			proof.Kept = append(proof.Kept, result)
		}
		proof.Passed = proof.Passed && result.Passed
	}
	proof.Diff = strings.Join(slices.DeleteFunc(diffs, func(d string) bool { return d == "" }), "")
	return proof, nil
}

// Attach gives the cases an agent change lesson's ticket carries as ready test cases: the cases that exposed it,
// then the kept good cases.
func (r Replayer) Attach(ctx context.Context, tenant string, l learning.Lesson) ([]learning.Case, error) {
	exposing, kept, err := r.casesOf(ctx, tenant, l)
	return slices.Concat(exposing, kept), err
}

func (r Replayer) casesOf(ctx context.Context, tenant string, l learning.Lesson) ([]learning.Case, []learning.Case,
	error,
) {
	all, err := r.Cases.Cases(ctx, tenant, l.Agent, learning.SortExposing, len(l.Evidence.Runs)+KeptCases)
	if err != nil {
		return nil, nil, fmt.Errorf("reading the cases that exposed %s: %w", l.ID, err)
	}
	exposing := slices.DeleteFunc(all, func(c learning.Case) bool { return !slices.Contains(l.Evidence.Runs, c.Run) })
	kept, err := r.Cases.Cases(ctx, tenant, l.Agent, learning.SortKept, KeptCases)
	if err != nil {
		return nil, nil, fmt.Errorf("reading the kept cases of %s: %w", l.Agent, err)
	}
	return exposing, kept, nil
}

func (r Replayer) trial(ctx context.Context, t Trial) (learning.CaseResult, string, error) {
	tools, err := NewRecorded(t.Case.Answers)
	if err != nil {
		return learning.CaseResult{}, "", err
	}
	after, err := r.Runner.Run(ctx, Trial{
		Tenant: t.Tenant, Agent: t.Agent, Case: t.Case, Tools: tools,
		Candidate: t.Candidate,
	})
	if err != nil {
		return learning.CaseResult{}, "", fmt.Errorf("replaying run %s: %w", t.Case.Run, err)
	}
	result := learning.CaseResult{Run: t.Case.Run, Before: t.Case.Output, After: after}
	return result, difference(t.Case.Run, t.Case.Output, after), nil
}
