package phasehwire_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

// noonOf is the moment every test starts at, a Monday noon.
func noonOf() time.Time { return time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC) }

// The words the tests share.
const (
	tenant         = "default"
	refund         = "refund"
	customer       = "customer"
	policies       = "policies"
	executed       = "executed"
	stripe         = "stripe"
	hubspot        = "hubspot"
	email          = "email"
	jira           = "jira"
	consoleTickets = "console"
	runOne         = "run_1"
	brainTouches   = "brain_touches"
	keyAgent       = "agent"
	agentMomo      = "momo"
	accessRead     = "read"
	keyLesson      = "lesson"
)

// guard is phase H wired over a real embedded store, as serve wires it.
type guard struct {
	w      *phasehwire.Wired
	store  *embedded.Store
	memory *memorystep.Store
	know   *knowledgestep.Store
	now    time.Time
}

func brainSettings() brain.Settings {
	return brain.Settings{Format: brain.SettingsFormat, Kinds: map[string]brain.KindSettings{
		customer: {
			Group: brain.Group("customers"), States: []string{"new", "active"}, Personal: []string{email},
			StuckDays: 7,
		},
		"invoice": {Group: brain.Group("money"), States: []string{"open", "paid"}, StuckDays: 3},
	}}
}

// option changes what the guard gives the wiring, as a serve flag or a compiled file would.
type option func(g *guard, in *phasehwire.Inputs)

func wiredGuard(t *testing.T, options ...option) *guard {
	t.Helper()
	st := openStore(t)
	root := bytes.Repeat([]byte{7}, 32)
	keys := memorytest.Derive(t, root)
	sealer, err := memory.NewSealer(keys.Seal, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	g := &guard{store: st, now: noonOf()}
	g.memory = &memorystep.Store{Driver: st.Memory(embedded.Name), Name: embedded.Name, Key: keys.Digest, Sealer: sealer}
	g.know = &knowledgestep.Store{Driver: st.Knowledge(embedded.Name), Name: embedded.Name}
	ids := 0
	in := phasehwire.Inputs{
		Tables: st, Store: st, Memory: g.memory, Knowledge: g.know, Learning: phasehwire.DefaultLearning(),
		Brain: brainSettings(), MemoryRoot: keys.Digest, Sealer: sealer, Tenant: tenant,
		Clock: func() time.Time { return g.now }, IDs: func() string { ids++; return fmt.Sprintf("id%04d", ids) },
		Agents: func() []string { return []string{refund} },
	}
	for _, option := range options {
		option(g, &in)
	}
	g.w, err = phasehwire.Wire(in)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// openStore opens a fresh embedded run database.
func openStore(t *testing.T) *embedded.Store {
	t.Helper()
	st, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// called is one built-in tool call through the ordinary tool path, and the connector.called values it left.
type called struct {
	output any
	err    error
	told   []map[string]any
}

// call calls a built-in tool as a run of agent would: through grant.Call with the guard's router, the tools table
// holding the built-in tools, and the caller the engine puts on the context.
func (g *guard) call(agent, name, access string, input any) called {
	step := &plan.Step{
		ID: "s", Kind: plan.KindTool, Tool: phasehwire.GrantName(name), Connection: builtin.Connection,
		Access: access,
	}
	var decoded any
	if data, err := json.Marshal(input); err == nil {
		_ = json.Unmarshal(data, &decoded)
	}
	var told []map[string]any
	c := grant.Call{
		Step: step, Input: decoded, Tools: g.w.Tools, Connector: g.w.Caller, Live: true,
		Tell: func(value map[string]any) { told = append(told, value) },
	}
	ctx := builtin.WithCaller(context.Background(), builtin.Caller{Tenant: tenant, Agent: agent, Run: "run_" + agent})
	answer, err := c.Send(ctx)
	c.Ended(answer, err)
	return called{output: answer.Output, err: err, told: told}
}

func toolOf(t *testing.T, tools *connections.Tools, name string) connections.Tool {
	t.Helper()
	tool, found := tools.Find(phasehwire.GrantName(name))
	if !found {
		t.Fatalf("the tools table holds no %s", name)
	}
	return tool
}

func jsonOf(t *testing.T, value any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func (g *guard) cases() learntable.Cases {
	db, tx, q := g.store.TableParts()
	return learntable.Cases{D: learntable.Dialect{DB: db, Tx: tx, Q: q}, Now: func() time.Time { return g.now }}
}
