package modelcall_test

import (
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/modelcall"
)

// Proves AC-33.
func TestAC33OnlyASchemaWithNoFieldBeyondPublicMayStream(t *testing.T) {
	for schema, want := range map[string]bool{
		``: true,
		`{"type":"object","properties":{"label":{"type":"string","dataClass":"public"}}}`:     true,
		`{"type":"object","properties":{"email":{"type":"string","dataClass":"personal"}}}`:   false,
		`{"type":"array","prefixItems":[{"type":"string"},{"dataClass":"confidential"}]}`:     false,
		`{"type":"array","items":[{"type":"string","dataClass":"public"},{"type":"number"}]}`: true,
		`{"type":`: false,
	} {
		if got := modelcall.Public(json.RawMessage(schema)); got != want {
			t.Errorf("schema %s streams %v, want %v", schema, got, want)
		}
	}
}
