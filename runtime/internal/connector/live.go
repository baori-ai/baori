package connector

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

// Live calls every connector tool a live guard runs: an mcp tool through its connection's client, and an API
// description or package tool through the executor. Each call is made by the guard, never the worker. Peers calls the
// entries of an agent connection in another runtime, signed with this runtime's key.
type Live struct {
	MCP        *Callers
	HTTP       *Executor
	Mail       Mailer
	Statements Mailer
	MySQL      Mailer
	Peers      Mailer
}

// Mailer calls the tools of a connection whose transport is not https: the connector driver seam the mail transport,
// SMTP and IMAP, and the postgres and mysql transports, a connection's declared statements, plug into.
type Mailer interface {
	Handles(tool connections.Tool) bool
	Expresses(tool connections.Tool) error
	Run(ctx context.Context, tool connections.Tool, input any) (any, error)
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
	if seam := l.seamOf(tool); seam != nil {
		output, err := seam.Run(ctx, tool, input)
		if err != nil {
			return nil, err
		}
		return declared(tool, output)
	}
	if l.HTTP == nil {
		return nil, stated(fmt.Errorf("%w: connection %s has no executor in this guard", ErrNotExpressed,
			tool.Connection))
	}
	return l.HTTP.Run(ctx, tool, input)
}

// declared checks a mail or statement answer against the tool's declared output schema, as JSON holds it, the same
// check the https executor makes. An answer that does not match is refused with an unknown outcome, so a write parks.
func declared(tool connections.Tool, output any) (any, error) {
	raw, _ := json.Marshal(output)
	var held any
	_ = json.Unmarshal(raw, &held)
	if err := checkOutput(tool, held); err != nil {
		return nil, fmt.Errorf("connection %s: %w", tool.Connection, err)
	}
	return output, nil
}

// Expresses says whether an API description or package tool is called live here, or gives its refusal sentence. It
// is the check an agent step's grant passes, so a tool a connection's source block names is refused: a knowledge sync
// calls it through Call, which never asks this.
func (l *Live) Expresses(tool connections.Tool) error {
	if l.HTTP != nil {
		if name, only := sourceOnly(l.HTTP.Source.Table, l.HTTP.Tools, tool); only {
			return sourceOnlyRefusal(name)
		}
	}
	if seam := l.seamOf(tool); seam != nil {
		return seam.Expresses(tool)
	}
	if l.HTTP == nil {
		return fmt.Errorf("%w: connection %s has no executor in this guard", ErrNotExpressed, tool.Connection)
	}
	return l.HTTP.Expresses(tool)
}

// seamOf is the transport seam that calls a tool instead of the https executor, or nil.
func (l *Live) seamOf(tool connections.Tool) Mailer {
	for _, seam := range []Mailer{l.Mail, l.Statements, l.MySQL, l.Peers} {
		if seam != nil && seam.Handles(tool) {
			return seam
		}
	}
	return nil
}

// DriverAgent is the driver of a connection to an agent in another runtime, whose calls the guard signs and sends.
const DriverAgent = "agent"

// Callability is what the guard says of one API description or package tool: whether a live run calls it, the
// hosts of its connection, or the one sentence a live run refuses it with.
type Callability struct {
	Tool    string   `json:"tool"`
	Live    bool     `json:"live"`
	Hosts   []string `json:"hosts,omitempty"`
	Refused string   `json:"refused,omitempty"`
}

// Callable says, for every API description and package tool in the compiled tools, sorted by name, whether the
// executor expresses it. Doctor and dev --live print this answer and never work it out themselves.
func Callable(table *connections.Table, tools *connections.Tools) []Callability {
	executor := &Executor{Source: Source{Table: table}, Tools: tools}
	found := []Callability{}
	for _, name := range slices.Sorted(maps.Keys(tools.Tools)) {
		tool := tools.Tools[name]
		if tool.Source != connections.SourceOpenAPI && tool.Source != connections.SourcePackage {
			continue
		}
		line := Callability{Tool: name, Live: true}
		if _, only := sourceOnly(table, tools, tool); only {
			line = Callability{Tool: name, Refused: sourceOnlyRefusal(name).Error()}
		} else if err := expresses(executor, tool); err != nil {
			line = Callability{Tool: name, Refused: err.Error()}
		} else if table != nil {
			line.Hosts = slices.Clone(table.Connections[tool.Connection].Hosts)
		}
		found = append(found, line)
	}
	return found
}

// expresses is the executor's answer for an https tool, and for a mail connection's tool that it is called over
// SMTP or IMAP by the mail executor.
func expresses(executor *Executor, tool connections.Tool) error {
	if executor.Source.Table == nil {
		return executor.Expresses(tool)
	}
	if held := executor.Source.Table.Connections[tool.Connection]; held.Driver == DriverAgent || held.Mail != nil ||
		((held.Postgres != nil || held.MySQL != nil) && tool.Statement != nil) {
		return nil
	}
	return executor.Expresses(tool)
}

// sourceOnly says a tool is one its connection's source block names, and gives its name: a knowledge sync reads the
// far side through it, and an agent grant never reaches it live.
func sourceOnly(table *connections.Table, tools *connections.Tools, tool connections.Tool) (string, bool) {
	if table == nil || tool.Source != connections.SourcePackage {
		return "", false
	}
	for _, short := range SourceToolsOf(table.Connections[tool.Connection].Source) {
		name := tool.Connection + "/" + short
		if held, found := tools.Find(name); found && held.Connection == tool.Connection && held.Hash == tool.Hash &&
			held.Method == tool.Method && held.Path == tool.Path {
			return name, true
		}
	}
	return "", false
}

func sourceOnlyRefusal(name string) error {
	return fmt.Errorf("%w: %s is called live only as a knowledge set's source, so an agent grant does not reach it. "+
		"Ask the knowledge set in the flow instead", ErrNotExpressed, name)
}

// SourceToolsOf names the tools a connection's source block names: the changes, read, export and search tool a
// knowledge sync calls, without the connection prefix.
func SourceToolsOf(source *connections.Source) []string {
	if source == nil {
		return nil
	}
	named := []string{source.Changes.Tool, source.Read.Tool}
	if source.Read.Export != nil {
		named = append(named, source.Read.Export.Tool)
	}
	if source.Search != nil {
		named = append(named, source.Search.Tool)
	}
	return named
}
