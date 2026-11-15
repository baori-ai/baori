package connector

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendorwire"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

// ErrNotExpressed marks a tool the executor cannot call live: it keeps its one refusal sentence in a live run and
// is never skipped. No key is read for it.
var ErrNotExpressed = errors.New("the guard cannot call this tool live")

type operationKey struct{}

// WithOperation carries the operation id of a write to the executor, which sends it as the vendor's idempotency key.
func WithOperation(ctx context.Context, operation string) context.Context {
	return context.WithValue(ctx, operationKey{}, operation)
}

type actorKey struct{}

// WithActor puts the run's trusted actor on a call's context, in the installation's one tenant, as its subject, so the
// token a call uses is chosen by the run and never by a step's input, and a run with no person carries none.
func WithActor(ctx context.Context, actor events.Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, [2]string{memory.DefaultTenant, actor.Subject()})
}

// ActorOf gives the tenant and actor a call's context carries, the default tenant and no actor when it carries none.
func ActorOf(ctx context.Context) (string, string) {
	held, ok := ctx.Value(actorKey{}).([2]string)
	if !ok {
		return memory.DefaultTenant, ""
	}
	return held[0], held[1]
}

// OperationOf gives the operation id a context carries, or nothing.
func OperationOf(ctx context.Context) string {
	operation, _ := ctx.Value(operationKey{}).(string)
	return operation
}

// call is one tool call as every attempt of it sends it.
type call struct {
	tool      connections.Tool
	grant     string
	operation string
	policy    connections.Policy
	signIn    *SignIn
	out       outbound
	reaskable bool
	attempts  int
	signed    *http.Request
	renewed   bool
}

func (c *call) write() bool {
	return c.tool.Access == "write"
}

func (e *Executor) server(connection connections.Connection) string {
	if connection.Server != "" {
		return connection.Server
	}
	if connection.Source != nil {
		return connection.Source.Server
	}
	return ""
}

// Expresses says whether the executor can call a tool live, or gives the one sentence it refuses it with: an openapi
// or package tool whose build gave it a request block that names no refusal, on a connection with an https server.
func (e *Executor) Expresses(tool connections.Tool) error {
	grant := tool.Connection + "/" + toolName(e.Tools, tool)
	if tool.Source != connections.SourceOpenAPI && tool.Source != connections.SourcePackage {
		return fmt.Errorf("%w: tool %s is not an API description or package tool", ErrNotExpressed, grant)
	}
	if tool.Request == nil || tool.Method == "" {
		return fmt.Errorf("%w: tool %s of connection %s was built without its request. Run baori build again",
			ErrNotExpressed, grant, tool.Connection)
	}
	if tool.Request.Refused != "" {
		return fmt.Errorf("%w: tool %s of connection %s: %s", ErrNotExpressed, grant, tool.Connection,
			tool.Request.Refused)
	}
	if e.Source.Table == nil || e.server(e.Source.Table.Connections[tool.Connection]) == "" {
		return fmt.Errorf("%w: tool %s of connection %s has no https server to call. Run baori build again",
			ErrNotExpressed, grant, tool.Connection)
	}
	return nil
}

func toolName(tools *connections.Tools, tool connections.Tool) string {
	if tools != nil {
		for name, held := range tools.Tools {
			if held.Hash == tool.Hash && held.Connection == tool.Connection {
				return name[len(tool.Connection)+1:]
			}
		}
	}
	return tool.Name
}

// Run calls one API description or package tool live, read or write, for a step the engine has authorized and
// whose approval is bound. The key is read here and no earlier. Its answer is checked against the output schema and
// has every secret taken out. A *Failure is a stated failure; any other error leaves it unknown whether the far side
// acted, so a write parks.
func (e *Executor) Run(ctx context.Context, tool connections.Tool, input any) (any, error) {
	if err := e.Expresses(tool); err != nil {
		return nil, stated(err)
	}
	grant := tool.Connection + "/" + toolName(e.Tools, tool)
	given, _ := input.(map[string]any)
	given = withFixed(tool.Input, given)
	if tool.Source == connections.SourcePackage {
		given = connections.Defaults(tool.Input, given)
	}
	compiled, err := schema.Compile("", tool.Input)
	if err != nil || len(compiled.Validate(given)) > 0 {
		return nil, stated(fmt.Errorf("connection %s: tool %s was given an input its schema refuses", tool.Connection,
			grant))
	}
	if err := vendorwire.Allowed(tool.Request.Allowed, given); err != nil {
		return nil, stated(fmt.Errorf("connection %s: tool %s: %w", tool.Connection, grant, err))
	}
	c, err := e.prepare(ctx, tool, grant, given)
	if err != nil {
		return nil, err
	}
	started := e.now()
	output, status, err := e.attempts(ctx, c)
	e.report(c, status, started, err)
	if err != nil {
		var failure *Failure
		if errors.As(err, &failure) {
			failure.Message = c.signIn.Secrets().Text(failure.Message)
			return nil, failure
		}
		return nil, errors.New(c.signIn.Secrets().Text(err.Error()))
	}
	cleaned, _ := c.signIn.Secrets().value(output)
	return cleaned, nil
}

func (e *Executor) prepare(ctx context.Context, tool connections.Tool, grant string, input map[string]any) (
	*call, error,
) {
	connection := e.Source.Table.Connections[tool.Connection]
	policy := e.Source.Table.Policy(tool.Connection)
	key := ""
	if tool.Access == "write" {
		key = policy.IdempotencyHeader
		if tool.Request.Idempotency != nil {
			key = tool.Request.Idempotency.Header
		}
	}
	operation := OperationOf(ctx)
	out, err := outboundOf(serverFor(e.server(connection), tool), tool, key, input, operation)
	if err != nil {
		return nil, stated(fmt.Errorf("connection %s: tool %s: %w", tool.Connection, grant, err))
	}
	signIn, err := e.signIn(tool.Connection)
	if err != nil {
		return nil, stated(err)
	}
	reaskable := operation != "" && (key != "" || tool.Request.Idempotency != nil)
	made := &call{
		tool: tool, grant: grant, operation: operation, policy: policy, signIn: signIn, out: out, reaskable: reaskable,
	}
	return made, e.composeMessage(ctx, made, input)
}

// report leaves one record of a live call: the connection, the tool, the operation id, the method, the host, the
// status, the attempts and the duration. Never a key, a query or a body.
func (e *Executor) report(c *call, status int, started time.Time, err error) {
	if e.Source.Logger == nil {
		return
	}
	host := ""
	if parsed, parseErr := url.Parse(c.out.address); parseErr == nil {
		host = parsed.Hostname()
	}
	outcome := "done"
	if err != nil {
		outcome = "failed"
	}
	e.Source.Logger.Info("live connector call", slog.String("connection", c.tool.Connection),
		slog.String("tool", c.grant), slog.String("operation", c.operation), slog.String("method", c.out.method),
		slog.String("host", host), slog.Int("status", status), slog.Int("attempts", c.attempts),
		slog.Duration("duration", e.now().Sub(started)), slog.String("outcome", outcome))
}

func (e *Executor) toolDoer(name string, limit int64) Doer {
	if e.Doer != nil {
		return e.Doer(name)
	}
	return &http.Client{
		Transport:     e.Source.network(name, limit),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
