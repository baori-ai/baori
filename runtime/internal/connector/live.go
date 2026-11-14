package connector

import (
	"context"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

// Live calls every connector tool a live guard runs: an mcp tool through its connection's client, and an API
// description or package tool through the executor. Each call is made by the guard, never the worker.
type Live struct {
	MCP  *Callers
	HTTP *Executor
}

// Call runs one tool by its source. A tool nothing here calls is refused with its sentence.
func (l *Live) Call(ctx context.Context, tool connections.Tool, input any) (any, error) {
	if tool.Source == connections.SourceMCP {
		if l.MCP == nil {
			return nil, stated(fmt.Errorf("%w: %s. Run baori build and start the guard again", ErrUnknown,
				tool.Connection))
		}
		return l.MCP.Call(ctx, tool, input)
	}
	if l.HTTP == nil {
		return nil, stated(fmt.Errorf("%w: connection %s has no executor in this guard", ErrNotExpressed,
			tool.Connection))
	}
	return l.HTTP.Run(ctx, tool, input)
}

// Expresses says whether an API description or package tool is called live here, or gives its refusal sentence.
func (l *Live) Expresses(tool connections.Tool) error {
	if l.HTTP == nil {
		return fmt.Errorf("%w: connection %s has no executor in this guard", ErrNotExpressed, tool.Connection)
	}
	return l.HTTP.Expresses(tool)
}
