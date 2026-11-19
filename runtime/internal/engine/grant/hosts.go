package grant

import (
	"errors"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// ErrNoConnections marks a live tool step refused because the guard holds no connections file.
var ErrNoConnections = errors.New("no connections file")

// ErrUnknownConnection marks a live tool step refused because its connection is not in the compiled connections.
var ErrUnknownConnection = errors.New("the connection is not declared")

// HostRefusal checks, in live mode, every host a tool step names against its connection's own compiled hosts. A step
// with no connection reaches nothing, so it may name no host. With no connections file, or a connection the file does
// not declare, a step on a connection reaches nothing.
func HostRefusal(table *connections.Table, s *plan.Step) error {
	if s.Connection == "" {
		return unconnected(s)
	}
	if table == nil {
		return fmt.Errorf("%w: tool %s runs on connection %s, but the guard was started with no connections file. "+
			"Run baori build and start the guard with --connections", ErrNoConnections, s.Tool, s.Connection)
	}
	if !table.Known(s.Connection) {
		return fmt.Errorf("%w: tool %s runs on connection %s, which the connections file does not declare. "+
			"Run baori build and start the guard again", ErrUnknownConnection, s.Tool, s.Connection)
	}
	for _, host := range s.Hosts {
		if err := table.Reach(s.Connection, host); err != nil {
			return fmt.Errorf("tool %s: %w", s.Tool, err)
		}
	}
	return nil
}

// unconnected passes a step with no connection only when it names no host, so it reaches nothing.
func unconnected(s *plan.Step) error {
	if len(s.Hosts) == 0 {
		return nil
	}
	return fmt.Errorf("%w: tool %s names the hosts %s but no connection, so it reaches nothing. "+
		"Declare the connection on the tool and build again", connections.ErrHostRefused, s.Tool,
		strings.Join(s.Hosts, ", "))
}

// LiveRefusal says why a tool step may not run in live mode: it names a host its connection does not hold or a
// connector tool the build did not compile for it.
func LiveRefusal(table *connections.Table, tools *connections.Tools, s *plan.Step, input, connector any) error {
	if err := HostRefusal(table, s); err != nil {
		return err
	}
	return ExpressedRefusal(tools, s, input, ExpressesOf(connector))
}
