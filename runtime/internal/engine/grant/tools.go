package grant

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

// ErrToolRefused marks a live connector tool step the guard refused before any call left.
var ErrToolRefused = errors.New("the connector tool is refused")

// ErrNotBuilt marks a live step on a tool of an API description or a connector package: this guard plays those on
// fakes only.
var ErrNotBuilt = errors.New("live HTTP calls are not built yet")

const buildAgain = "Run baori build and start the guard again"

// IsConnector says whether a tool step names a connector tool: its name carries a connection prefix.
func IsConnector(s *plan.Step) bool {
	return strings.Contains(s.Tool, "/")
}

// Tool finds, in live mode, the compiled connector tool a step may run. A step whose name carries a connection
// prefix runs only when the tools table holds that tool under the step's connection at the step's access, so a plan
// edited to name a tool the build never compiled, or to call a write as a read, is refused before any call.
func Tool(tools *connections.Tools, s *plan.Step) (connections.Tool, error) {
	prefix, _, _ := strings.Cut(s.Tool, "/")
	if prefix != s.Connection {
		return connections.Tool{}, fmt.Errorf("%w: tool %s belongs to connection %s, but its step runs on %s. %s",
			ErrToolRefused, s.Tool, prefix, connectionOf(s), buildAgain)
	}
	if tools == nil {
		return connections.Tool{}, fmt.Errorf("%w: tool %s is a connector tool, but the guard holds no tools file. "+
			"Run baori build and start the guard with --tools", ErrToolRefused, s.Tool)
	}
	found, ok := tools.Find(s.Tool)
	if !ok || found.Connection != s.Connection {
		return connections.Tool{}, fmt.Errorf("%w: tool %s is not among the compiled tools of connection %s, so it "+
			"never runs. %s", ErrToolRefused, s.Tool, s.Connection, buildAgain)
	}
	if found.Access != s.Access {
		return connections.Tool{}, fmt.Errorf("%w: the plan runs tool %s as a %s, and the build compiled it as a %s. %s",
			ErrToolRefused, s.Tool, s.Access, found.Access, buildAgain)
	}
	return found, nil
}

func connectionOf(s *plan.Step) string {
	if s.Connection == "" {
		return "no connection"
	}
	return "connection " + s.Connection
}

// InputRefusal checks the input of a connector tool against the tool's own input schema, before anything leaves for
// the far side. The sentence names where the input breaks the schema and never the value.
func InputRefusal(name string, tool connections.Tool, input any) error {
	compiled, err := schema.Compile("", tool.Input)
	if err != nil {
		return fmt.Errorf("%w: the input schema of tool %s cannot be read: %w. %s", ErrToolRefused, name, err, buildAgain)
	}
	if input == nil {
		input = map[string]any{}
	}
	if problems := compiled.Validate(input); len(problems) > 0 {
		return fmt.Errorf("%w: tool %s was given an input its schema refuses: %s", ErrToolRefused, name, problems[0])
	}
	return nil
}

// ToolRefusal is the live check of a tool step against the compiled connector tools: nothing for a tool the project
// wrote, and for a connector tool the table, the access and the input. A tool of an API description or a connector
// package is refused here, before any key is read and before any network contact.
func ToolRefusal(tools *connections.Tools, s *plan.Step, input any) error {
	return ExpressedRefusal(tools, s, input, nil)
}

// Expresses says whether this guard calls an API description or package tool live, or gives the one sentence it
// refuses it with. Nil calls none of them.
type Expresses func(connections.Tool) error

// ExpressedRefusal is ToolRefusal for a guard whose connector calls the API description and package tools it
// expresses. A tool it does not express keeps its one sentence, and with nothing that expresses, the sentence says
// it plays on fakes only.
func ExpressedRefusal(tools *connections.Tools, s *plan.Step, input any, expresses Expresses) error {
	if !IsConnector(s) {
		return nil
	}
	found, err := Tool(tools, s)
	if err != nil {
		return err
	}
	if found.Source != connections.SourceMCP && expresses == nil {
		return fmt.Errorf("%w: tool %s of connection %s plays on fakes only in this version, so it was not called, "+
			"no key was read and no host was reached. Play it with baori dev", ErrNotBuilt, s.Tool, s.Connection)
	}
	if found.Source != connections.SourceMCP {
		if err := expresses(found); err != nil {
			return fmt.Errorf("%w: %w, so it was not called, no key was read and no host was reached", ErrToolRefused,
				err)
		}
	}
	return InputRefusal(s.Tool, found, input)
}

// ReadPinnedAsWrite refuses a connector tool step declared as a read whose tool the pins in tools.json declare a write:
// such a step would write while every approval around it treats it as a read. The guard owns the live route, so it
// refuses the step at load as well as at the call, and nothing is sent.
func ReadPinnedAsWrite(tools *connections.Tools, s *plan.Step) error {
	if !IsConnector(s) || s.Access == plan.AccessWrite || tools == nil {
		return nil
	}
	if found, ok := tools.Find(s.Tool); ok && found.Access == plan.AccessWrite {
		return fmt.Errorf("%w: the plan runs tool %s as a read, and tools.json pins it as a write, so it never runs. %s",
			ErrToolRefused, s.Tool, buildAgain)
	}
	return nil
}

// expresser is a connector that also calls the API description and package tools it expresses.
type expresser interface {
	Expresses(tool connections.Tool) error
}

// ExpressesOf gives the check of the API description and package tools a connector calls, or nil when it calls none.
func ExpressesOf(connector any) Expresses {
	if found, ok := connector.(expresser); ok {
		return found.Expresses
	}
	return nil
}

// Uncallable says why nothing in this guard calls a connector tool: no connector, or an API description or package
// tool the connector does not express.
func Uncallable(connector any, tools *connections.Tools, s *plan.Step, input any) error {
	found, err := Tool(tools, s)
	if err != nil {
		return err
	}
	expresses := ExpressesOf(connector)
	if connector == nil || found.Source != connections.SourceMCP && expresses == nil {
		return fmt.Errorf("%w: tool %s has nothing in this guard that calls it", ErrToolRefused, s.Tool)
	}
	if found.Source != connections.SourceMCP {
		return ExpressedRefusal(tools, s, input, expresses)
	}
	return nil
}

// OutputSchema is the output schema of a step: its connector tool's, or the one its plan declares.
func OutputSchema(tools *connections.Tools, s *plan.Step) json.RawMessage {
	if found, ok := tools.Find(s.Tool); ok && IsConnector(s) {
		return found.Output
	}
	return s.Output
}
