package builtin_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
)

var _ grant.Caller = (*builtin.Registry)(nil)

const (
	momo   = "momo"
	tenant = "acme"
)

func signals() builtin.Tool {
	return builtin.Tool{
		Name: "runs.signals", Access: builtin.AccessRead, Description: "The signals of finished runs.",
		Agents: []string{momo}, Input: json.RawMessage(`{"type":"object"}`), Output: json.RawMessage(`{}`),
		Run: func(_ context.Context, c builtin.Caller, input json.RawMessage) (any, error) {
			return map[string]string{"tenant": c.Tenant, "input": string(input)}, nil
		},
	}
}

// registered registers the signals tool and gives it as the registry lists it.
func registered(t *testing.T, r *builtin.Registry) connections.Tool {
	t.Helper()
	if err := r.Register(signals()); err != nil {
		t.Fatal(err)
	}
	tool := toolOf(t, r)
	if tool.Connection != builtin.Connection || tool.Source != "builtin" || tool.Hash != builtin.Hash(signals()) {
		t.Errorf("the listed tool is %+v", tool)
	}
	return tool
}

func toolOf(t *testing.T, r *builtin.Registry) connections.Tool {
	t.Helper()
	tools := r.Tools()
	if len(tools) != 1 {
		t.Fatalf("the registry lists %d tools", len(tools))
	}
	return tools[0]
}

// @obligation AC-7
// TestOnlyOfferedAgentsReachABuiltInTool calls a tool offered to momo as momo, as refund, with no caller and by an
// unknown name, and registers its name twice.
func TestOnlyOfferedAgentsReachABuiltInTool(t *testing.T) {
	r := builtin.New()
	tool := registered(t, r)
	asMomo := builtin.WithCaller(context.Background(), builtin.Caller{Tenant: tenant, Agent: momo, Run: "run_1"})
	answer, err := r.Call(asMomo, tool, map[string]int{"page": 1})
	if got, _ := answer.(map[string]string); err != nil || got["tenant"] != tenant || got["input"] != `{"page":1}` {
		t.Errorf("momo's call gave %v %v", answer, err)
	}
	refund := builtin.WithCaller(context.Background(), builtin.Caller{Tenant: tenant, Agent: "refund"})
	if _, err := r.Call(refund, tool, nil); !errors.Is(err, builtin.ErrNotOffered) {
		t.Errorf("refund's call gave %v, want ErrNotOffered", err)
	}
	if _, err := r.Call(context.Background(), tool, nil); !errors.Is(err, builtin.ErrNotOffered) {
		t.Errorf("a call with no caller gave %v, want ErrNotOffered", err)
	}
	unknown := tool
	unknown.Name = "runs.everything"
	if _, err := r.Call(asMomo, unknown, nil); !errors.Is(err, builtin.ErrUnknownTool) {
		t.Errorf("an unknown tool gave %v, want ErrUnknownTool", err)
	}
	if err := r.Register(signals()); !errors.Is(err, builtin.ErrDuplicate) {
		t.Errorf("a second register gave %v, want ErrDuplicate", err)
	}
}

// @obligation AC-7
// TestACallIsScopedAndATornToolIsRefused refuses a tool that is not whole, a call with no tenant, a call to another
// connection's tool of the same name and an input that is not JSON.
func TestACallIsScopedAndATornToolIsRefused(t *testing.T) {
	r := builtin.New()
	torn := signals()
	torn.Access = "admin"
	if err := r.Register(torn); !errors.Is(err, builtin.ErrBadTool) {
		t.Errorf("a tool of access admin gave %v", err)
	}
	if err := r.Register(signals()); err != nil {
		t.Fatal(err)
	}
	tool := toolOf(t, r)
	noTenant := builtin.WithCaller(context.Background(), builtin.Caller{Agent: momo})
	if _, err := r.Call(noTenant, tool, nil); !errors.Is(err, builtin.ErrNotOffered) {
		t.Errorf("a call with no tenant gave %v", err)
	}
	elsewhere := tool
	elsewhere.Connection = "jira"
	asMomo := builtin.WithCaller(context.Background(), builtin.Caller{Tenant: tenant, Agent: momo})
	if _, err := r.Call(asMomo, elsewhere, nil); !errors.Is(err, builtin.ErrUnknownTool) {
		t.Errorf("another connection's tool gave %v", err)
	}
	if _, err := r.Call(asMomo, tool, func() {}); err == nil {
		t.Error("an input that is not JSON was sent")
	}
	for _, input := range []any{json.RawMessage(`{"a":1}`), []byte(`{"a":2}`), nil} {
		if _, err := r.Call(asMomo, tool, input); err != nil {
			t.Errorf("the input %v gave %v", input, err)
		}
	}
	if caller, ok := builtin.CallerOf(asMomo); !ok || caller.Tenant != tenant {
		t.Errorf("the caller read back as %+v", caller)
	}
}
