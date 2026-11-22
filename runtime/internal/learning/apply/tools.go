package apply

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/replay"
	"github.com/baori-ai/baori/runtime/internal/learning/rewrite"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// Momo is the only agent the apply tools are offered to.
const Momo = "momo"

// The names of the two built-in tools.
const (
	ToolApply  = "lessons.apply"
	ToolReplay = "lessons.replay"
)

// ErrNoLesson marks a replay of a lesson that is not kept.
var ErrNoLesson = errors.New("no such lesson")

const applyInput = `{"type":"object","required":["lessons"],"additionalProperties":false,"properties":{` +
	`"lessons":{"type":"array","items":{"type":"string"}},"rewrites":{"type":"array","items":{"type":"object",` +
	`"required":["set","documents"],"properties":{"set":{"type":"string"},"documents":{"type":"array"},` +
	`"removes":{"type":"array"}}}}}}`

const replayInput = `{"type":"object","required":["lesson"],"additionalProperties":false,"properties":{` +
	`"lesson":{"type":"string"},"documents":{"type":"array","items":{"type":"object","required":["id","text"],` +
	`"properties":{"id":{"type":"string"},"text":{"type":"string"}}}}}}`

const applyOutput = `{"type":"object","required":["sets","memory","tickets","refused","failed","skipped"]}`

const replayOutput = `{"type":"object","required":["passed","exposing","kept","diff"],"properties":{` +
	`"passed":{"type":"boolean"},"exposing":{"type":"integer"},"kept":{"type":"integer"},"diff":{"type":"string"}}}`

// Register adds lessons.apply (write) and lessons.replay (read) for Momo.
func Register(r *builtin.Registry, d Deps) error {
	for _, t := range []builtin.Tool{
		{
			Name: ToolApply, Access: builtin.AccessWrite, Agents: []string{Momo}, Run: d.applyTool,
			Description: "Write the approved lessons of this run: knowledge and memory at once behind the rewrite " +
				"guards, agent changes as tickets.",
			Input: json.RawMessage(applyInput), Output: json.RawMessage(applyOutput),
		},
		{
			Name: ToolReplay, Access: builtin.AccessRead, Agents: []string{Momo}, Run: d.replayTool,
			Description: "Replay a knowledge or memory lesson on its exposing case and the kept good cases with " +
				"recorded tool answers only.",
			Input: json.RawMessage(replayInput), Output: json.RawMessage(replayOutput),
		},
	} {
		if err := r.Register(t); err != nil {
			return fmt.Errorf("registering %s: %w", t.Name, err)
		}
	}
	return nil
}

type applyAsked struct {
	Lessons  []string           `json:"lessons"`
	Rewrites []rewrite.Proposal `json:"rewrites"`
}

func (d Deps) applyTool(ctx context.Context, c builtin.Caller, input json.RawMessage) (any, error) {
	var asked applyAsked
	if err := json.Unmarshal(input, &asked); err != nil {
		return nil, fmt.Errorf("reading the input of %s: %w", ToolApply, err)
	}
	return d.Apply(ctx, Request{Tenant: c.Tenant, Run: c.Run, Lessons: asked.Lessons, Rewrites: asked.Rewrites})
}

type replayAsked struct {
	Lesson    string        `json:"lesson"`
	Documents []rewrite.Doc `json:"documents"`
}

// Card is a proof as the proposal card carries it: whether it passed, how many cases of each sort ran and the exact
// difference.
type Card struct {
	Passed   bool   `json:"passed"`
	Exposing int    `json:"exposing"`
	Kept     int    `json:"kept"`
	Diff     string `json:"diff"`
}

func (d Deps) replayTool(ctx context.Context, c builtin.Caller, input json.RawMessage) (any, error) {
	var asked replayAsked
	if err := json.Unmarshal(input, &asked); err != nil {
		return nil, fmt.Errorf("reading the input of %s: %w", ToolReplay, err)
	}
	l, found, err := d.Lessons.Lesson(ctx, c.Tenant, asked.Lesson)
	if err != nil {
		return nil, fmt.Errorf("reading lesson %s: %w", asked.Lesson, err)
	}
	if !found {
		return nil, fmt.Errorf("%w: %s", ErrNoLesson, asked.Lesson)
	}
	candidate, err := candidateOf(c.Tenant, l, asked.Documents)
	if err != nil {
		return nil, err
	}
	proof, err := d.Replay.Prove(ctx, c.Tenant, l, candidate)
	if err != nil {
		return nil, err
	}
	return Card{Passed: proof.Passed, Exposing: len(proof.Exposing), Kept: len(proof.Kept), Diff: proof.Diff}, nil
}

// candidateOf gives what a replay puts in place: the documents asked for, else the lesson as a plain entry of its set
// for a knowledge lesson, or as its field of its record for a memory lesson.
func candidateOf(tenant string, l learning.Lesson, docs []rewrite.Doc) (replay.Candidate, error) {
	if l.Kind == learning.KindMemory {
		key, field, err := keyOf(tenant, l.Target)
		if err != nil {
			return replay.Candidate{}, err
		}
		return replay.Candidate{Memory: []memwire.Put{{Key: key, Body: memwire.Body{
			Fields: map[string]any{field: l.Text},
		}}}}, nil
	}
	chosen := docs
	if len(chosen) == 0 {
		chosen = []rewrite.Doc{{ID: rewrite.PlainPrefix + l.ID, Text: l.Text, Lessons: []string{l.ID}}}
	}
	c := replay.Candidate{}
	for _, d := range chosen {
		c.Knowledge = append(c.Knowledge, kwire.Document{
			Set: l.Target, Source: rewrite.Source, Document: d.ID, Passages: []kwire.Passage{{Text: d.Text}},
		})
	}
	return c, nil
}
