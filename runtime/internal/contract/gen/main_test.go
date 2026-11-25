package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	stateName  = "state"
	sourceName = "source-upload"
)

func writeReaders(t *testing.T, bodies map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range contractNames() {
		body, ok := bodies[name]
		if !ok {
			body = `{"$defs":{}}`
		}
		if err := os.WriteFile(filepath.Join(dir, name+".json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const everyShape = `{
  "$defs": {
    "label": {"type": "string", "description": "` + "line one\\nline two that is long enough to be cut " +
	`and it keeps going past one hundred characters so the comment is shortened at a word"},
    "flag": {"const": "yes"},
    "loose": {},
    "tags": {"type": "object", "additionalProperties": {"type": "number"}},
    "bag": {"type": "object"},
    "ref": {"$ref": "https://baori.ai/schema/reader/common/v1.json#/$defs/digest"},
    "own": {"$ref": "#/$defs/label"}
  },
  "type": "object",
  "required": ["id", "inner"],
  "properties": {
    "id": {"type": "string"},
    "count": {"type": "integer"},
    "ratio": {"type": "number"},
    "on": {"type": "boolean"},
    "inner": {"type": "object", "required": ["a"], "properties": {"a": {"type": "string"}}},
    "list": {"type": "array", "items": {"type": "object", "properties": {"b": {"type": "string"}}}},
    "maybe": {"oneOf": [{"type": "null"}, {"type": "string"}]},
    "either": {"oneOf": [{"type": "string"}, {"type": "integer"}]},
    "digest": {"$ref": "https://baori.ai/schema/reader/common/v1.json#/$defs/digest"},
    "sub-name_x": {"$ref": "#/$defs/label"}
  }
}`

const upload = `{"components":{"schemas":{
  "Digest":{"type":"string"},
  "Request":{"type":"object","required":["d"],"properties":{"d":{"$ref":"#/components/schemas/Digest"}}}}}}`

func TestEveryShapeGetsAGoType(t *testing.T) {
	dir := writeReaders(t, map[string]string{
		"release":  everyShape,
		sourceName: upload,
		"common":   `{"$defs":{"digest":{"type":"string"},"name":{"$ref":"#/$defs/digest"}}}`,
	})
	files, err := generate(dir)
	if err != nil {
		t.Fatal(err)
	}
	var code []byte
	for _, name := range sortedFiles(files) {
		code = append(code, files[name]...)
	}
	flat := strings.Join(strings.Fields(string(code)), " ")
	for _, want := range []string{
		"type Digest string", "type Name Digest", "type ReleaseLabelDef string", "type ReleaseFlagDef string",
		"type ReleaseTagsDef map[string]float64", "type ReleaseBagDef map[string]json.RawMessage",
		"type ReleaseRefDef Digest", "type ReleaseOwnDef ReleaseLabelDef", "type ReleaseLooseDef json.RawMessage",
		"Maybe *string", "Either json.RawMessage", "Count *int64", "Ratio *float64", "On *bool",
		"SubNameX *ReleaseLabelDef", "Inner ReleaseInner", "List []ReleaseListItem", "type SourceUploadRequest struct",
		"D SourceUploadDigest", "ID string",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("the output lacks %q:\n%s", want, code)
		}
	}
}

// @obligation AC-13
func TestAKeywordTheGeneratorDoesNotKnowFailsTheRun(t *testing.T) {
	cases := map[string]string{
		"definition": `{"$defs":{"thing":{"type":"string","dependentRequired":{}}}}`,
		"property":   `{"$defs":{},"type":"object","properties":{"a":{"type":"string","contentEncoding":"base64"}}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := generate(writeReaders(t, map[string]string{"release": body}))
			if err == nil || !strings.Contains(err.Error(), "does not know") {
				t.Errorf("got %v, want an error that names the keyword", err)
			}
		})
	}
}

func TestABrokenSchemaSetIsRefused(t *testing.T) {
	cases := map[string]map[string]string{
		"not JSON":        {stateName: "{"},
		"not an object":   {stateName: `{"$defs":{"a":3}}`},
		"bad reference":   {stateName: `{"$defs":{"a":{"$ref":"other.json"}}}`},
		"bad inner type":  {stateName: `{"$defs":{},"type":"object","properties":{"a":3}}`},
		"bad array items": {stateName: `{"$defs":{"a":{"type":"array","items":3}}}`},
		"bad map value":   {stateName: `{"$defs":{"a":{"type":"object","additionalProperties":{"x":1}}}}`},
		"bad component":   {sourceName: `{"components":{"schemas":{"A":3}}}`},
		"bad nullable":    {stateName: `{"$defs":{},"type":"object","properties":{"a":{"oneOf":[{"type":"null"},3]}}}`},
		"bad nested": {stateName: `{"$defs":{},"type":"object","properties":{` +
			`"a":{"type":"object","properties":{"b":3}}}}`},
		"two of one name": {stateName: `{"$defs":{"a_b":{"type":"string"},"a-b":{"type":"string"}}}`},
	}
	for name, bodies := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := generate(writeReaders(t, bodies)); err == nil {
				t.Error("a broken schema must fail the run")
			}
		})
	}
	if _, err := generate(t.TempDir()); err == nil {
		t.Error("a missing schema file must fail the run")
	}
}
