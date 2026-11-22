package momoswitch

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/builtin"
)

// Agent is the only agent momo.ready is offered to.
const Agent = "momo"

// Register adds momo.ready, the read tool Momo's flow asks first: whether it may run, which agents it reviews and the
// budget share it may spend. When it says not ready, the flow stops with nothing read and nothing spent.
func Register(r *builtin.Registry, d Deps) error {
	err := r.Register(builtin.Tool{
		Name: "momo.ready", Access: builtin.AccessRead, Agents: []string{Agent},
		Description: "Says whether Momo may run now, for which agents, with what budget share.",
		Input:       json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{}}`),
		Output:      json.RawMessage(`{"type":"object"}`),
		Run: func(ctx context.Context, c builtin.Caller, _ json.RawMessage) (any, error) {
			return d.Plan(ctx, c.Tenant)
		},
	})
	if err != nil {
		return fmt.Errorf("registering momo.ready: %w", err)
	}
	return nil
}
