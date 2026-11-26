package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"

	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/mail"
	"github.com/baori-ai/baori/runtime/internal/connector/statements"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/mcp/client"
	"github.com/baori-ai/baori/runtime/internal/server"
)

const mcpUsage = "use `guard mcp list --connections <file> <connection>` or " +
	"`guard mcp call --connections <file> <connection> <tool>` with the arguments as JSON on standard input"

// mcpStreams is what `guard mcp` reads and writes: the arguments of a call, the JSON answer, the guard's own
// environment and where a refused server request is logged.
type mcpStreams struct {
	in  io.Reader
	out io.Writer
	log io.Writer
	env func(string) string
}

// mcpAnswer is the one JSON document `guard mcp` prints: the list or the result, or the kind of failure and its
// sentence. It never holds a key, a request header or a server body.
type mcpAnswer struct {
	OK      bool            `json:"ok"`
	Kind    string          `json:"kind,omitempty"`
	Message string          `json:"message,omitempty"`
	Listing *client.Listing `json:"listing,omitempty"`
	Result  *client.Result  `json:"result,omitempty"`
}

type mcpKind struct {
	problem error
	kind    string
}

// mcpKinds names each failure for the build and the record command, the first match winning.
func mcpKinds() []mcpKind {
	return []mcpKind{
		{connector.ErrNoKey, "no-key"},
		{connector.ErrUnknown, "unknown-connection"},
		{connections.ErrHostRefused, "host"},
		{client.ErrTimeout, "timeout"},
		{client.ErrRefused, "refused"},
		{client.ErrVersion, "version"},
		{client.ErrRedirect, "redirect"},
		{client.ErrTooLarge, "too-large"},
		{client.ErrDrift, "drift"},
		{client.ErrUnreachable, "unreachable"},
	}
}

func failed(err error) mcpAnswer {
	for _, one := range mcpKinds() {
		if errors.Is(err, one.problem) {
			return mcpAnswer{Kind: one.kind, Message: err.Error()}
		}
	}
	return mcpAnswer{Kind: "malformed", Message: err.Error()}
}

func parseMCP(args []string) (string, []string, error) {
	var file string
	flags := flag.NewFlagSet("mcp", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&file, "connections", ".baori/connections.json", "the compiled connections")
	if err := flags.Parse(args); err != nil {
		return "", nil, fmt.Errorf("guard mcp: %w, %s", err, mcpUsage)
	}
	return file, flags.Args(), nil
}

func argumentsOf(in io.Reader) (json.RawMessage, error) {
	data, err := io.ReadAll(io.LimitReader(in, client.MaxBody))
	if err != nil {
		return nil, fmt.Errorf("guard mcp call: the arguments could not be read: %w", err)
	}
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil || object == nil {
		return nil, errors.New("guard mcp call: the arguments on standard input are not a JSON object")
	}
	return data, nil
}

func answerMCP(ctx context.Context, table *connections.Table, names []string, streams mcpStreams) (mcpAnswer, error) {
	logger := slog.New(slog.NewTextHandler(streams.log, nil))
	source := connector.Source{Table: table, Env: streams.env, Logger: logger, Pinning: true}
	built, err := connector.NewClient(source, names[0])
	if err != nil {
		return failed(err), nil
	}
	if len(names) == 1 {
		listing, err := built.List(ctx)
		if err != nil {
			return failed(err), nil
		}
		listing = connector.SecretsOf(source, names[0]).Listing(listing)
		return mcpAnswer{OK: true, Listing: &listing}, nil
	}
	arguments, err := argumentsOf(streams.in)
	if err != nil {
		return mcpAnswer{}, err
	}
	result, err := built.Call(ctx, names[1], arguments)
	if err != nil {
		return failed(err), nil
	}
	return mcpAnswer{OK: true, Result: &result}, nil
}

// runMCP reaches the MCP server of one connection for the build and the record command, so the key is read here, in
// the guard's own process, and never by the caller. `list` prints the tool list with every key value the server
// echoed in it taken out, `call` runs one tool once.
func runMCP(ctx context.Context, args []string, streams mcpStreams) error {
	if len(args) == 0 || (args[0] != "list" && args[0] != "call") {
		return errors.New("guard mcp: " + mcpUsage)
	}
	file, names, err := parseMCP(args[1:])
	if err != nil {
		return err
	}
	if want := map[string]int{"list": 1, "call": 2}[args[0]]; len(names) != want {
		return errors.New("guard mcp " + args[0] + ": " + mcpUsage)
	}
	table, err := connections.Load(file)
	if err != nil {
		return fmt.Errorf("guard mcp: %w", err)
	}
	answer, err := answerMCP(ctx, table, names, streams)
	if err != nil {
		return err
	}
	return json.NewEncoder(streams.out).Encode(answer)
}

// connectorOf builds, for a live guard, what calls the connector tools: the mcp tools, each connection held against
// its pins at start, and the API description and package tools the executor expresses. The key is read here, from the
// guard's environment, only when a call is made, never by the worker. On a test environment, mail goes only inside the
// reach and the rest is held (testEnv; nil on production). On fakes nothing is built or reached.
func connectorOf(
	ctx context.Context, s serving, table *connections.Table, tools *connections.Tools, calls *framewire.Peers,
	testEnv *framewire.TestEnv,
) engine.Connector {
	if s.options.mode != engine.ModeLive {
		return nil
	}
	source := connector.Source{Table: table, Env: s.env, Logger: s.logger}
	if held := signInsOf(s, table); held != nil {
		source.Tokens = held
	}
	return &connector.Live{
		MCP: connector.Pinned(ctx, source, tools), HTTP: &connector.Executor{Source: source, Tools: tools},
		Mail:       testEnv.Wrap(&mail.Executor{Source: source, Tools: tools}),
		Statements: &statements.Executor{Source: source, Tools: tools},
		MySQL:      &statements.MySQL{Source: source, Tools: tools}, Peers: calls.Seam(table),
	}
}

// hintFetcher reads the item a hint notice names with its route's fetch tool, a compiled read tool, through the live
// connector. On fakes it reads none, so a notice is keyed on its id alone.
func hintFetcher(live engine.Connector, tools *connections.Tools) door.Fetcher {
	if live == nil {
		return nil
	}
	return func(ctx context.Context, route entries.Route, input any) (any, error) {
		name := route.Signing.Connection + "/" + route.Signing.Fetch
		tool, found := tools.Find(name)
		if !found || tool.Access != "read" {
			return nil, fmt.Errorf("the fetch tool %s is not a compiled read tool. Run baori build again", name)
		}
		return live.Call(ctx, tool, input)
	}
}

// reachOf lists, for a live guard, the connector tools the executor expresses and their hosts, from the same answer
// guard tools gives. On fakes a run reaches nothing.
func reachOf(s serving, table *connections.Table, tools *connections.Tools) []server.Reach {
	if s.options.mode != engine.ModeLive || tools == nil {
		return nil
	}
	reach := []server.Reach{}
	for _, line := range connector.Callable(table, tools) {
		if line.Live {
			reach = append(reach, server.Reach{Tool: line.Tool, Hosts: line.Hosts})
		}
	}
	return reach
}
