// Package builtin is the built-in baori connection, served in-process by the guard: the tools Momo and the Brain
// agents reach the run database through. A built-in tool is reached only through the ordinary tool path (agent.yaml
// tools access, the permission snapshot, the fence and the connector.called audit), never by a direct Go call from the
// engine; the Registry is the tool caller that path ends in for the baori connection. Each tool is offered only to
// the agents it lists, and every call is scoped to the calling run's tenant.
package builtin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

// Connection is the name of the built-in connection.
const Connection = "baori"

// Source is the source of every built-in tool.
const Source = "builtin"

// The two accesses of a built-in tool.
const (
	AccessRead  = "read"
	AccessWrite = "write"
)

// Caller is the run a tool call comes from: its tenant, its agent and its run id.
type Caller struct {
	Tenant string
	Agent  string
	Run    string
}

type callerKey struct{}

// WithCaller gives a context that carries the calling run.
func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, c)
}

// CallerOf gives the calling run a context carries.
func CallerOf(ctx context.Context) (Caller, bool) {
	c, ok := ctx.Value(callerKey{}).(Caller)
	return c, ok
}

// Func runs a built-in tool for its caller, every read scoped to c.Tenant.
type Func func(ctx context.Context, c Caller, input json.RawMessage) (any, error)

// Tool is one built-in tool: its name, its access (read or write), its description, the only agents it is offered
// to, its input and output schemas, and what it runs.
type Tool struct {
	Name        string
	Access      string
	Description string
	Agents      []string
	Input       json.RawMessage
	Output      json.RawMessage
	Run         Func
}

// The errors of the registry.
var (
	ErrDuplicate   = errors.New("a built-in tool of that name is registered already")
	ErrBadTool     = errors.New("a built-in tool needs a name, read or write access, an agent and something to run")
	ErrNotOffered  = errors.New("the built-in tool is not offered to the calling agent")
	ErrUnknownTool = errors.New("no built-in tool of that name")
)

// Registry holds the built-in tools.
type Registry struct {
	mu    sync.RWMutex
	tools map[string]Tool
}

// New gives an empty registry.
func New() *Registry {
	return &Registry{tools: map[string]Tool{}}
}

// Register adds a tool, refusing a reused name and a tool that is not whole.
func (r *Registry) Register(t Tool) error {
	if t.Name == "" || (t.Access != AccessRead && t.Access != AccessWrite) || len(t.Agents) == 0 || t.Run == nil {
		return fmt.Errorf("%w: %q", ErrBadTool, t.Name)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, taken := r.tools[t.Name]; taken {
		return fmt.Errorf("%w: %s", ErrDuplicate, t.Name)
	}
	t.Agents = slices.Clone(t.Agents)
	r.tools[t.Name] = t
	return nil
}

// Hash is the sha256 of a tool's name, access and schemas, each ended by a NUL.
func Hash(t Tool) string {
	sum := sha256.New()
	for _, part := range [][]byte{[]byte(t.Name), []byte(t.Access), t.Input, t.Output} {
		sum.Write(part)
		sum.Write([]byte{0})
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// Tools gives every built-in tool as a tool of the baori connection, by name.
func (r *Registry) Tools() []connections.Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.tools))
	for name := range r.tools {
		names = append(names, name)
	}
	sort.Strings(names)
	tools := make([]connections.Tool, 0, len(names))
	for _, name := range names {
		t := r.tools[name]
		tools = append(tools, connections.Tool{
			Connection: Connection, Source: Source, Access: t.Access, Name: t.Name, Description: t.Description,
			Input: t.Input, Output: t.Output, Hash: Hash(t),
		})
	}
	return tools
}

// Offered says whether a tool is offered to an agent.
func (t Tool) Offered(agent string) bool {
	return slices.Contains(t.Agents, agent)
}

// Call runs a built-in tool for the run its context carries, refusing an unknown tool, a call with no caller or no
// tenant, and a caller the tool is not offered to. It is the grant.Caller of the baori connection.
func (r *Registry) Call(ctx context.Context, tool connections.Tool, input any) (any, error) {
	r.mu.RLock()
	t, found := r.tools[tool.Name]
	r.mu.RUnlock()
	if !found || tool.Connection != Connection {
		return nil, fmt.Errorf("%w: %s/%s", ErrUnknownTool, tool.Connection, tool.Name)
	}
	caller, ok := CallerOf(ctx)
	if !ok || caller.Tenant == "" || !t.Offered(caller.Agent) {
		return nil, fmt.Errorf("%w: %s to %q", ErrNotOffered, t.Name, caller.Agent)
	}
	raw, err := rawOf(input)
	if err != nil {
		return nil, err
	}
	return t.Run(ctx, caller, raw)
}

func rawOf(input any) (json.RawMessage, error) {
	switch held := input.(type) {
	case json.RawMessage:
		return held, nil
	case []byte:
		return held, nil
	case nil:
		return json.RawMessage(`{}`), nil
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("the input of a built-in tool is not JSON: %w", err)
	}
	return raw, nil
}
