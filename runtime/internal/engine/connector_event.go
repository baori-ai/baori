package engine

import (
	"encoding/json"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// The fields of a connector.called value besides its step, and what they hold.
const (
	keyConnection   = "connection"
	keyTool         = "tool"
	keyAccess       = "access"
	keyHash         = "hash"
	keySource       = "source"
	outcomeExecuted = "executed"
	outcomeRefused  = "refused"
	sourceLive      = "live"
	secretRemoved   = "[secret removed]"
	classKey        = "dataClass"
	classSecret     = "secret"
)

// connectorValue names a connector tool for the audit trail: its connection, its grant name, read or write, and the
// hash the build compiled when the tools table holds the tool. It never carries an input or an answer.
func (r *runner) connectorValue(a at, outcome string) map[string]any {
	connection, _, _ := strings.Cut(a.step.Tool, "/")
	value := map[string]any{
		keyStep: ref(a), keyConnection: connection, keyTool: a.step.Tool, keyAccess: a.step.Access, keyOutcome: outcome,
	}
	if tool, ok := r.e.options.Tools.Find(a.step.Tool); ok && tool.Hash != "" {
		value[keyHash] = tool.Hash
	}
	return value
}

// sourceOf says where the answer of a connector tool came from. In live mode the guard made the call itself. On
// fakes it is the worker's word, taken only when it is one of the three a worker may give.
func sourceOf(mode, stated string) string {
	if mode == ModeLive {
		return sourceLive
	}
	switch stated {
	case "recorded", "example", "fake":
		return stated
	}
	return ""
}

// connectorExecuted leaves the event of a connector tool that answered.
func (r *runner) connectorExecuted(a at, answer wire.ExecuteResponse) {
	value := r.connectorValue(a, outcomeExecuted)
	if source := sourceOf(r.e.options.Mode, answer.Source); source != "" {
		value[keySource] = source
	}
	r.custom(a, events.NameConnectorCalled, value)
}

// connectorRefused leaves the event of a connector tool the guard stopped before any call. A step on a tool the
// project wrote leaves none.
func (r *runner) connectorRefused(a at, err error) {
	if !grant.IsConnector(a.step) {
		return
	}
	value := r.connectorValue(a, outcomeRefused)
	value[keyReason] = err.Error()
	r.custom(a, events.NameConnectorCalled, value)
}

// shownInput is the input of a step as an event may carry it. For a connector tool the build compiled, every value
// its input schema marks secret is left out; every other step shows its input whole.
func (r *runner) shownInput(a at) any {
	if !grant.IsConnector(a.step) {
		return a.input
	}
	tool, ok := r.e.options.Tools.Find(a.step.Tool)
	var schema map[string]any
	if !ok || json.Unmarshal(tool.Input, &schema) != nil {
		return a.input
	}
	return withoutSecrets(schema, a.input)
}

// withoutSecrets is a value with every part its schema marks secret replaced, through objects and lists.
func withoutSecrets(schema map[string]any, value any) any {
	if schema[classKey] == classSecret {
		return secretRemoved
	}
	switch held := value.(type) {
	case map[string]any:
		properties, _ := schema["properties"].(map[string]any)
		shown := make(map[string]any, len(held))
		for name, inner := range held {
			shown[name] = inner
			if property, ok := properties[name].(map[string]any); ok {
				shown[name] = withoutSecrets(property, inner)
			}
		}
		return shown
	case []any:
		items, ok := schema["items"].(map[string]any)
		if !ok {
			return value
		}
		shown := make([]any, len(held))
		for i, inner := range held {
			shown[i] = withoutSecrets(items, inner)
		}
		return shown
	}
	return value
}
