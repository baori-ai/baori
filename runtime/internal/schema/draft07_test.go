package schema_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/schema"
)

const draft07 = `{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "type": "object",
  "properties": {
    "key": {"$ref": "#/definitions/key"},
    "pair": {
      "type": "array", "items": [{"type": "string"}, {"type": "integer"}], "additionalItems": {"type": "boolean"}
    }
  },
  "required": ["key"],
  "additionalProperties": false,
  "definitions": {"key": {"type": "string", "minLength": 2}}
}`

func TestAC1904Draft07SchemaWithDefinitionsAndTupleItemsIsChecked(t *testing.T) {
	compiled, err := schema.Compile("", []byte(draft07))
	if err != nil {
		t.Fatalf("a draft-07 schema must compile: %v", err)
	}
	for name, value := range map[string]string{
		"valid":        `{"key":"ab","pair":["x",2,true]}`,
		"no tuple":     `{"key":"ab"}`,
		"short tuple":  `{"key":"ab","pair":["x"]}`,
		"only the key": `{"key":"abc"}`,
	} {
		if problems := compiled.Validate(decoded(t, value)); len(problems) != 0 {
			t.Errorf("%s: %v", name, problems)
		}
	}
	for name, value := range map[string]string{
		"definition refused": `{"key":"a"}`,
		"missing key":        `{"pair":["x"]}`,
		"tuple position":     `{"key":"ab","pair":[1,2]}`,
		"tuple second":       `{"key":"ab","pair":["x","y"]}`,
		"additional items":   `{"key":"ab","pair":["x",2,"no"]}`,
		"extra property":     `{"key":"ab","more":1}`,
	} {
		if problems := compiled.Validate(decoded(t, value)); len(problems) == 0 {
			t.Errorf("%s: an invalid value passed", name)
		}
	}
}

// TestAC1904ThePinnedJiraAndLinearSchemasCompileAndCheck reads one of the two fixed pins, never outside input.
func TestAC1904ThePinnedJiraAndLinearSchemasCompileAndCheck(t *testing.T) {
	for _, pin := range []string{"jira", "linear"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "packages", "connector-"+pin, "pinned.json")) //nolint:gosec
		if err != nil {
			t.Fatal(err)
		}
		var pinned struct {
			Tools []struct {
				Name  string          `json:"name"`
				Input json.RawMessage `json:"input"`
			} `json:"tools"`
		}
		if err := json.Unmarshal(raw, &pinned); err != nil || len(pinned.Tools) == 0 {
			t.Fatalf("%s pin: %v", pin, err)
		}
		for _, tool := range pinned.Tools {
			compiled, err := schema.Compile("", tool.Input)
			if err != nil {
				t.Fatalf("%s/%s must compile: %v", pin, tool.Name, err)
			}
			if problems := compiled.Validate(map[string]any{"unknownField": 1}); len(problems) == 0 {
				t.Errorf("%s/%s: an invalid value passed", pin, tool.Name)
			}
		}
	}
}
