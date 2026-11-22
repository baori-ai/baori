package tools

import (
	"context"
	"encoding/json"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/learning"
)

type proposed struct {
	Agent        string            `json:"agent"`
	AgentVersion string            `json:"agentVersion"`
	Kind         learning.Kind     `json:"kind"`
	Path         learning.Path     `json:"path"`
	Text         string            `json:"text"`
	Target       string            `json:"target"`
	Expects      learning.Measure  `json:"expects"`
	Confidence   float64           `json:"confidence"`
	Evidence     learning.Evidence `json:"evidence"`
}

func (d Deps) propose(ctx context.Context, c builtin.Caller, input json.RawMessage) (any, error) {
	var in proposed
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	made, err := d.Proposer.Propose(ctx, c.Tenant, learning.Lesson{
		Agent: in.Agent, AgentVersion: in.AgentVersion, Kind: in.Kind, Path: in.Path, Text: in.Text,
		Target: in.Target, Expects: in.Expects, Confidence: in.Confidence, Evidence: in.Evidence,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": made.ID, "state": string(made.State), "confidence": made.Confidence}, nil
}
