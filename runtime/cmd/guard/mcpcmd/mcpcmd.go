// Package mcpcmd is guard mcp: it reaches the MCP server of one connection for the build and the record command, so
// a connection's key is read in the guard's own process and never by the caller.
package mcpcmd

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/mcp/client"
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

// Run is guard mcp with its arguments: in holds a call's arguments, out takes the JSON answer, log takes a refused
// server request and env is the guard's own environment.
func Run(ctx context.Context, args []string, in io.Reader, out, log io.Writer, env func(string) string) error {
	return runMCP(ctx, args, mcpStreams{in: in, out: out, log: log, env: env})
}
