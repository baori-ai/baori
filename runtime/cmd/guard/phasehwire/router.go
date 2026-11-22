package phasehwire

import (
	"context"
	"errors"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
)

// ErrNoConnector refuses a call of a connector tool when the guard has no live connector.
var ErrNoConnector = errors.New("this guard calls no connector tool but the built-in baori ones")

// errNotExpressed refuses a tool that is neither built in nor expressed by the live connector.
var errNotExpressed = errors.New("the tool is neither built in nor expressed by the live connector")

// Caller is the guard's one tool caller (FR-27): connection baori goes to the built-in registry, every other
// connection to the live connector.
type Caller interface {
	Call(ctx context.Context, tool connections.Tool, input any) (any, error)
}

// Router sends a call of the built-in baori connection to the registry and every other call to the live connector.
type Router struct {
	Builtin *builtin.Registry
	Live    Caller
}

// Call calls the tool through the registry or the live connector.
func (r Router) Call(ctx context.Context, tool connections.Tool, input any) (any, error) {
	if tool.Connection == builtin.Connection {
		return r.Builtin.Call(ctx, tool, input)
	}
	if r.Live == nil {
		return nil, ErrNoConnector
	}
	return r.Live.Call(ctx, tool, input)
}

// Expresses says the built-in tools are called here and asks the live connector of every other tool.
func (r Router) Expresses(tool connections.Tool) error {
	if tool.Source == builtin.Source {
		return nil
	}
	if expresses := grant.ExpressesOf(r.Live); expresses != nil {
		return expresses(tool)
	}
	return errNotExpressed
}

// GrantName is the name an agent.yaml grants a built-in tool by: the connection, then the registry name with each
// dot as a hyphen, as grant names are kebab case (baori/lessons-apply for lessons.apply).
func GrantName(name string) string {
	return builtin.Connection + "/" + strings.ReplaceAll(name, ".", "-")
}

// WithBuiltins gives a copy of the compiled tools table with every registered built-in tool under its grant name.
func WithBuiltins(compiled *connections.Tools, r *builtin.Registry) *connections.Tools {
	merged := &connections.Tools{Format: 1, Tools: map[string]connections.Tool{}}
	if compiled != nil {
		merged.Format = compiled.Format
		for name, tool := range compiled.Tools {
			merged.Tools[name] = tool
		}
	}
	for _, tool := range r.Tools() {
		merged.Tools[GrantName(tool.Name)] = tool
	}
	return merged
}
