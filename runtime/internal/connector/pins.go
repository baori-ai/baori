package connector

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/bind"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/mcp/client"
)

// ErrPinned marks a connection refused at start: its server's tools differ from the pins, or it could not be listed.
var ErrPinned = errors.New("the connection is refused until the guard restarts")

// ToolHash gives the hash of one listed tool the way the build takes it: the sha256 of the canonical JSON of its
// name, its description and its schemas, the output schema left out when the server states none.
func ToolHash(tool client.Tool) (string, error) {
	hashed := map[string]any{"name": tool.Name, "description": tool.Description, "input": tool.InputSchema}
	if len(tool.OutputSchema) > 0 {
		hashed["output"] = tool.OutputSchema
	}
	return bind.Digest(hashed)
}

func pinnedOf(tools *connections.Tools, connection string) map[string]connections.Tool {
	pinned := map[string]connections.Tool{}
	if tools == nil {
		return pinned
	}
	for _, tool := range tools.Tools {
		if tool.Source == connections.SourceMCP && tool.Connection == connection {
			pinned[tool.Name] = tool
		}
	}
	return pinned
}

func sameJSON(a, b any) bool {
	left, errLeft := bind.Digest(a)
	right, errRight := bind.Digest(b)
	return errLeft == nil && errRight == nil && left == right
}

func changedParts(pin connections.Tool, listed client.Tool) string {
	switch {
	case pin.Description != listed.Description:
		return "its description changed"
	case !sameJSON(pin.Input, listed.InputSchema):
		return "its input schema changed"
	default:
		return "its output schema changed"
	}
}

// differences names each tool that is new, gone or changed, by its name and the part that changed, never by a value.
func differences(pinned map[string]connections.Tool, listing client.Listing) []string {
	var lines []string
	listed := map[string]bool{}
	for _, tool := range listing.Tools {
		listed[tool.Name] = true
		pin, known := pinned[tool.Name]
		if !known {
			lines = append(lines, fmt.Sprintf("tool %s is new on the server", tool.Name))
			continue
		}
		if hash, err := ToolHash(tool); err != nil || hash != pin.Hash {
			lines = append(lines, fmt.Sprintf("tool %s: %s", tool.Name, changedParts(pin, tool)))
		}
	}
	for name := range pinned {
		if !listed[name] {
			lines = append(lines, fmt.Sprintf("tool %s is gone from the server", name))
		}
	}
	slices.Sort(lines)
	return lines
}

func acceptCommand(name string) string {
	return "baori connections:accept " + name
}

// checkPins lists the tools of one connection with every key value taken out and holds them against its pins.
func checkPins(ctx context.Context, held built, name string, tools *connections.Tools, logger *slog.Logger) error {
	listing, err := held.client.List(ctx)
	if err != nil {
		logger.Warn("connection refused: its server could not be reached at start to check its tools",
			slog.String("connection", name), slog.Any("error", held.secrets.Text(err.Error())))
		return fmt.Errorf("%w: connection %s could not be reached at start to check its tools against the pins",
			ErrPinned, name)
	}
	lines := differences(pinnedOf(tools, name), held.secrets.Listing(listing))
	if len(lines) == 0 {
		return nil
	}
	logger.Warn("connection refused: its server's tools differ from the pins",
		slog.String("connection", name), slog.String("diff", strings.Join(lines, "; ")),
		slog.String("accept", acceptCommand(name)))
	return fmt.Errorf("%w: the tools of connection %s differ from the pins. Run %s, then baori build, and "+
		"restart the guard", ErrPinned, name, acceptCommand(name))
}

// Pinned builds the callers of a live guard, then lists each mcp connection's tools and holds their hashes against
// the tools file. A connection whose tools differ, or whose server cannot be reached, is refused until the guard
// restarts, and the log names what changed and the accept command. Every other connection starts as before.
func Pinned(ctx context.Context, source Source, tools *connections.Tools) *Callers {
	callers := NewCallers(source)
	logger := source.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	for name, held := range callers.clients {
		if held.err != nil {
			continue
		}
		if err := checkPins(ctx, held, name, tools, logger); err != nil {
			held.err = err
			callers.clients[name] = held
		}
	}
	return callers
}
