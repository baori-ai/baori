package connector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/mcp/client"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

// ErrAnswer marks an answer the guard will not pass on: it cannot be read, or it fails the pinned output schema.
var ErrAnswer = errors.New("the server's answer is refused")

// Failure is a call that ended with a stated failure: it did not leave, or the server answered that it did not act.
// Any other error of a call leaves it unknown whether the server acted.
type Failure struct {
	Message string
	// Untrusted marks a sentence that carries the server's own text.
	Untrusted bool
	// Cause is the kind of failure a source tells apart, such as ErrGone, when it is one.
	Cause error
}

// Unwrap gives the kind of failure, so errors.Is finds it.
func (f *Failure) Unwrap() error {
	return f.Cause
}

// kindOf gives the kind of failure a source tells apart, or nil.
func kindOf(err error) error {
	for _, kind := range []error{ErrGone, ErrNotGiven, ErrSignIn, ErrBound} {
		if errors.Is(err, kind) {
			return kind
		}
	}
	return nil
}

// Error gives the sentence.
func (f *Failure) Error() string {
	return f.Message
}

type built struct {
	client  *client.Client
	err     error
	secrets Secrets
}

// Callers calls the tools of the project's mcp connections for a live guard. The worker holds no key and sees no
// server, so the guard makes the call itself.
type Callers struct {
	clients map[string]built
}

// NewCallers builds one client per mcp connection from the compiled connections and the guard's environment, as the
// model callers are built. A connection whose key is not set keeps its sentence, and each of its calls gives it.
func NewCallers(source Source) *Callers {
	callers := &Callers{clients: map[string]built{}}
	if source.Table == nil {
		return callers
	}
	for name, connection := range source.Table.Connections {
		if connection.Driver != connections.DriverMCP {
			continue
		}
		made, err := NewClient(source, name)
		callers.clients[name] = built{client: made, err: err, secrets: SecretsOf(source, name)}
	}
	return callers
}

func stated(err error) error {
	return &Failure{Message: err.Error(), Cause: kindOf(err)}
}

// outputOf reads the answer of a call: the structured content when the server gives it, or its text under `text`.
func outputOf(result client.Result) (any, error) {
	if len(result.Structured) == 0 {
		return map[string]any{"text": result.Text()}, nil
	}
	var output any
	if err := json.Unmarshal(result.Structured, &output); err != nil {
		return nil, fmt.Errorf("%w: its structured content cannot be read", ErrAnswer)
	}
	return output, nil
}

func checkOutput(tool connections.Tool, output any) error {
	compiled, err := schema.Compile("", tool.Output)
	if err != nil {
		return fmt.Errorf("%w: the pinned output schema cannot be read: %w", ErrAnswer, err)
	}
	if problems := compiled.Validate(output); len(problems) > 0 {
		return fmt.Errorf("%w: it does not match the pinned output schema: %s", ErrAnswer, problems[0])
	}
	return nil
}

// Call runs one mcp tool once, by the server's own pinned name, and gives its answer checked against the pinned
// output schema. No sentence holds the key, and none echoes an answer the guard refused.
func (c *Callers) Call(ctx context.Context, tool connections.Tool, input any) (any, error) {
	held, known := c.clients[tool.Connection]
	if !known {
		return nil, stated(fmt.Errorf("%w: %s. Run baori build and start the guard again", ErrUnknown, tool.Connection))
	}
	if held.err != nil {
		return nil, stated(held.err)
	}
	if input == nil {
		input = map[string]any{}
	}
	arguments, err := json.Marshal(input)
	if err != nil {
		return nil, stated(fmt.Errorf("connection %s: the input cannot be sent: %w", tool.Connection, err))
	}
	result, err := held.client.Call(ctx, tool.Name, arguments)
	if err != nil {
		return nil, sorted(err)
	}
	result = held.secrets.Result(result)
	if result.IsError {
		return nil, &Failure{Untrusted: true, Message: fmt.Sprintf(
			"connection %s: the server answered tool %s with an error, in its own words, which are not trusted: %s",
			tool.Connection, tool.Name, result.Text())}
	}
	output, err := outputOf(result)
	if err == nil {
		err = checkOutput(tool, output)
	}
	if err != nil {
		return nil, fmt.Errorf("connection %s: %w", tool.Connection, err)
	}
	return output, nil
}

// sorted tells a call that did not leave, or that the server says it did not take, from one with no usable answer.
func sorted(err error) error {
	if errors.Is(err, client.ErrDrift) {
		return stated(fmt.Errorf("%w. Run baori build again", err))
	}
	if errors.Is(err, client.ErrNotSent) {
		return stated(err)
	}
	return err
}
