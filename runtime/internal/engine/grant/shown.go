package grant

import (
	"encoding/json"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// The words of a schema that mark a value secret, and what an event shows in its place.
const (
	secretRemoved = "[secret removed]"
	classKey      = "dataClass"
	classSecret   = "secret"
)

// The sources a worker may give for the answer of a connector tool on fakes, and the one the guard gives itself.
const (
	SourceRecorded = "recorded"
	SourceExample  = "example"
	SourceFake     = "fake"
	SourceLive     = "live"
)

// Source says where the answer of a connector tool came from. In live mode the guard made the call itself. On fakes
// it is the worker's word, taken only when it is one of the three a worker may give.
func Source(live bool, stated string) string {
	if live {
		return SourceLive
	}
	switch stated {
	case SourceRecorded, SourceExample, SourceFake:
		return stated
	}
	return ""
}

// ShownInput is the input of a step as an event may carry it. For a connector tool the build compiled, every value
// its input schema marks secret is left out; every other step shows its input whole.
func ShownInput(tools *connections.Tools, s *plan.Step, input any) any {
	if !IsConnector(s) {
		return input
	}
	tool, ok := tools.Find(s.Tool)
	var schema map[string]any
	if !ok || json.Unmarshal(tool.Input, &schema) != nil {
		return input
	}
	return withoutSecrets(schema, input)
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
