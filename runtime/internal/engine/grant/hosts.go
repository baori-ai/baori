package grant

import (
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// ErrNoConnections marks a live tool step refused because the guard holds no connections file.
var ErrNoConnections = errors.New("no connections file")

// HostRefusal checks, in live mode, every host a tool step names against its connection's own compiled hosts. With
// no connections file, a step on a connection reaches nothing.
func HostRefusal(table *connections.Table, s *plan.Step) error {
	if s.Connection == "" {
		return nil
	}
	if table == nil {
		return fmt.Errorf("%w: tool %s runs on connection %s, but the guard was started with no connections file. "+
			"Run baori build and start the guard with --connections", ErrNoConnections, s.Tool, s.Connection)
	}
	for _, host := range s.Hosts {
		if err := table.Reach(s.Connection, host); err != nil {
			return fmt.Errorf("tool %s: %w", s.Tool, err)
		}
	}
	return nil
}
