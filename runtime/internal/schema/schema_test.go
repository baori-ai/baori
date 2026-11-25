package schema_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/schema"
)

func decoded(t *testing.T, text string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatalf("decoding %s: %v", text, err)
	}
	return value
}

const keywordCases = `[
{"name":"type string","schema":{"type":"string"},"pass":"a","fail":1},
{"name":"type number","schema":{"type":"number"},"pass":1.5,"fail":"a"},
{"name":"type integer","schema":{"type":"integer"},"pass":2,"fail":2.5},
{"name":"type boolean","schema":{"type":"boolean"},"pass":true,"fail":1},
{"name":"type object","schema":{"type":"object"},"pass":{},"fail":[]},
{"name":"type array","schema":{"type":"array"},"pass":[],"fail":{}},
{"name":"type null","schema":{"type":"null"},"pass":null,"fail":0},
{"name":"type list takes null","schema":{"type":["string","null"]},"pass":null,"fail":1},
{"name":"type list takes text","schema":{"type":["string","null"]},"pass":"a","fail":false},
{"name":"const","schema":{"const":"a"},"pass":"a","fail":"b"},
{"name":"enum","schema":{"enum":["a",1]},"pass":1,"fail":2},
{"name":"required","schema":{"required":["a"]},"pass":{"a":1},"fail":{}},
{"name":"properties","schema":{"properties":{"a":{"type":"string"}}},"pass":{"a":"x"},"fail":{"a":1}},
{"name":"additional false","schema":{"properties":{"a":{}},"additionalProperties":false},"pass":{"a":1},"fail":{"b":1}},
{"name":"additional schema","schema":{"additionalProperties":{"type":"string"}},"pass":{"b":"x"},"fail":{"b":1}},
{"name":"propertyNames","schema":{"propertyNames":{"pattern":"^a"}},"pass":{"ab":1},"fail":{"b":1}},
{"name":"minProperties","schema":{"minProperties":1},"pass":{"a":1},"fail":{}},
{"name":"items","schema":{"items":{"type":"string"}},"pass":["a"],"fail":[1]},
{"name":"uniqueItems","schema":{"uniqueItems":true},"pass":[1,2],"fail":[1,1]},
{"name":"minItems","schema":{"minItems":1},"pass":[1],"fail":[]},
{"name":"maxItems","schema":{"maxItems":1},"pass":[1],"fail":[1,2]},
{"name":"minLength","schema":{"minLength":2},"pass":"ab","fail":"a"},
{"name":"maxLength","schema":{"maxLength":1},"pass":"a","fail":"ab"},
{"name":"pattern","schema":{"pattern":"^a$"},"pass":"a","fail":"b"},
{"name":"minimum","schema":{"minimum":1},"pass":1,"fail":0},
{"name":"maximum","schema":{"maximum":1},"pass":1,"fail":2},
{"name":"oneOf","schema":{"oneOf":[{"type":"string"},{"minLength":1}]},"pass":"","fail":"a"},
{"name":"anyOf","schema":{"anyOf":[{"type":"string"},{"type":"number"}]},"pass":1,"fail":true},
{"name":"allOf","schema":{"allOf":[{"type":"string"},{"minLength":1}]},"pass":"a","fail":""},
{"name":"if then","schema":{"if":{"const":1},"then":{"type":"string"}},"pass":2,"fail":1},
{"name":"if else","schema":{"if":{"const":1},"else":{"const":3}},"pass":3,"fail":2},
{"name":"ref","schema":{"$ref":"#/$defs/a","$defs":{"a":{"type":"string"}}},"pass":"a","fail":1},
{"name":"true and false","schema":{"properties":{"a":true,"b":false}},"pass":{"a":1},"fail":{"b":1}},
{"name":"annotations ignored","schema":{"title":"t","description":"d","default":1,"examples":[],"format":"x",
  "dataClass":"personal","$schema":"s","x-baori-contract-version":"1.0.0","type":"string"},"pass":"a","fail":1},
{"name":"contract annotations ignored","schema":{"x-open":true,"x-known-values":["a"],"x-reader-pattern":"^b$",
  "type":"string"},"pass":"c","fail":1},
{"name":"untrusted beside dataClass","schema":{"properties":{"body":{"type":"string","dataClass":"personal",
  "untrusted":true},"id":{"type":"string","untrusted":false}}},"pass":{"body":"a","id":"b"},"fail":{"body":1}},
{"name":"recursive ref","schema":{"properties":{"next":{"$ref":"#"},"v":{"type":"string"}}},
  "pass":{"next":{"v":"a"}},"fail":{"next":{"v":1}}}
]`

func TestEveryKeywordPassesAndFails(t *testing.T) {
	var cases []struct {
		Name   string          `json:"name"`
		Schema json.RawMessage `json:"schema"`
		Pass   any             `json:"pass"`
		Fail   any             `json:"fail"`
	}
	if err := json.Unmarshal([]byte(keywordCases), &cases); err != nil {
		t.Fatalf("reading the cases: %v", err)
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			s, err := schema.Compile("", tc.Schema)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			if got := s.Validate(tc.Pass); len(got) != 0 {
				t.Errorf("%v: got problems %v, want none", tc.Pass, got)
			}
			if got := s.Validate(tc.Fail); len(got) == 0 {
				t.Errorf("%v: got no problem, want one", tc.Fail)
			}
		})
	}
}

func TestKeywordsIgnoreValuesOfOtherTypes(t *testing.T) {
	cases := []struct {
		name   string
		schema string
		value  string
	}{
		{"pattern on a number", `{"pattern":"a"}`, `1`},
		{"minimum on a string", `{"minimum":1}`, `"a"`},
		{"items on an object", `{"items":{"type":"string"}}`, `{}`},
		{"required on a list", `{"required":["a"]}`, `[]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := schema.Compile("", []byte(tc.schema))
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			if got := s.Validate(decoded(t, tc.value)); len(got) != 0 {
				t.Errorf("got problems %v, want none", got)
			}
		})
	}
}

const refusalCases = `[
{"name":"unknown keyword","schema":{"dependentRequired":{}},"want":"not known to this checker"},
{"name":"nested unknown keyword","schema":{"properties":{"a":{"contains":{}}}},"want":"not known to this checker"},
{"name":"bad type name","schema":{"type":"text"},"want":"not a JSON type"},
{"name":"type not text","schema":{"type":1},"want":"must be a string"},
{"name":"type list empty","schema":{"type":[]},"want":"list of strings"},
{"name":"type list not text","schema":{"type":[1]},"want":"list of strings"},
{"name":"type list bad name","schema":{"type":["string","text"]},"want":"not a JSON type"},
{"name":"enum not a list","schema":{"enum":1},"want":"must be a list"},
{"name":"required not a list","schema":{"required":"a"},"want":"list of strings"},
{"name":"required not strings","schema":{"required":[1]},"want":"list of strings"},
{"name":"properties not an object","schema":{"properties":1},"want":"must be an object"},
{"name":"properties unknown","schema":{"properties":{"a":{"nope":1}}},"want":"not known"},
{"name":"additional unknown","schema":{"additionalProperties":{"nope":1}},"want":"not known"},
{"name":"names unknown","schema":{"propertyNames":{"nope":1}},"want":"not known"},
{"name":"items unknown","schema":{"items":{"nope":1}},"want":"not known"},
{"name":"minProperties not whole","schema":{"minProperties":1.5},"want":"whole number"},
{"name":"minItems not whole","schema":{"minItems":"a"},"want":"whole number"},
{"name":"maxItems not whole","schema":{"maxItems":"a"},"want":"whole number"},
{"name":"minLength not whole","schema":{"minLength":"a"},"want":"whole number"},
{"name":"maxLength not whole","schema":{"maxLength":"a"},"want":"whole number"},
{"name":"pattern not text","schema":{"pattern":1},"want":"must be a string"},
{"name":"pattern not a regexp","schema":{"pattern":"("},"want":"regular expression"},
{"name":"minimum not a number","schema":{"minimum":"a"},"want":"must be a number"},
{"name":"uniqueItems not boolean","schema":{"uniqueItems":1},"want":"must be a boolean"},
{"name":"untrusted not boolean","schema":{"untrusted":"yes"},"want":"must be a boolean"},
{"name":"ref not text","schema":{"$ref":1},"want":"must be a string"},
{"name":"ref to nothing","schema":{"$ref":"#/$defs/nope"},"want":"nothing at"},
{"name":"ref to another document","schema":{"$ref":"other.json#/a"},"want":"not loaded"},
{"name":"ref not a URL","schema":{"$ref":"%zz"},"want":"not a URL"},
{"name":"oneOf not a list","schema":{"oneOf":1},"want":"list of schemas"},
{"name":"anyOf not a list","schema":{"anyOf":1},"want":"list of schemas"},
{"name":"allOf not a list","schema":{"allOf":1},"want":"list of schemas"},
{"name":"oneOf unknown","schema":{"oneOf":[{"nope":1}]},"want":"not known"},
{"name":"anyOf unknown","schema":{"anyOf":[{"nope":1}]},"want":"not known"},
{"name":"allOf unknown","schema":{"allOf":[{"nope":1}]},"want":"not known"},
{"name":"if unknown","schema":{"if":{"nope":1}},"want":"not known"},
{"name":"then unknown","schema":{"if":{},"then":{"nope":1}},"want":"not known"},
{"name":"else unknown","schema":{"if":{},"else":{"nope":1}},"want":"not known"},
{"name":"not a schema","schema":{"properties":{"a":1}},"want":"must be an object or a boolean"},
{"name":"id not a URL","schema":{"$id":"%zz","type":"string"},"want":"not a URL"}
]`

// @obligation AC-14
func TestCompileRefusesWhatItCannotCheck(t *testing.T) {
	var cases []struct {
		Name   string          `json:"name"`
		Schema json.RawMessage `json:"schema"`
		Want   string          `json:"want"`
	}
	if err := json.Unmarshal([]byte(refusalCases), &cases); err != nil {
		t.Fatalf("reading the cases: %v", err)
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			_, err := schema.Compile("", tc.Schema)
			if err == nil {
				t.Fatalf("got no error, want one containing %q", tc.Want)
			}
			if !strings.Contains(err.Error(), tc.Want) {
				t.Errorf("got %q, want it to contain %q", err, tc.Want)
			}
		})
	}
}

func TestCompileRefusesASchemaThatIsNotJSON(t *testing.T) {
	if _, err := schema.Compile("", []byte("{")); err == nil {
		t.Errorf("got no error, want one")
	}
}

func TestProblemsNameWhereAndWhy(t *testing.T) {
	s, err := schema.Compile("", []byte(`{"properties":{"a":{"items":{"type":"string"}}},"type":"object"}`))
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	cases := []struct {
		name  string
		value string
		want  string
	}{
		{"nested", `{"a":[1]}`, "/a/0 is not of type string"},
		{"at the root", `1`, "the value is not of type object"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := s.Validate(decoded(t, tc.value))
			if len(got) != 1 || got[0].String() != tc.want {
				t.Errorf("got %v, want %q", got, tc.want)
			}
		})
	}
}

func TestRefAcrossDocumentsAndEscapedNames(t *testing.T) {
	first := `{"$id":"https://x.example/a.json","$ref":"b.json#/$defs/c~1d/items/0"}`
	second := `{"$id":"https://x.example/b.json","$defs":{"c/d":{"items":[{"type":"string"}]}}}`
	s, err := schema.Compile("", []byte(first), []byte(second))
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if got := s.Validate("a"); len(got) != 0 {
		t.Errorf("got problems %v, want none", got)
	}
	if got := s.Validate(1.0); len(got) == 0 {
		t.Errorf("got no problem, want one")
	}
}

func TestCompileAtAReferenceAndALaterDocumentFailing(t *testing.T) {
	if _, err := schema.Compile("%zz", []byte(`{}`)); err == nil {
		t.Errorf("a ref that is not a URL: got no error")
	}
	if _, err := schema.Compile("", []byte(`{}`), []byte(`{`)); err == nil {
		t.Errorf("a second document that is not JSON: got no error")
	}
	if _, err := schema.Compile("#/a/b", []byte(`{"a":1}`)); err == nil {
		t.Errorf("a pointer through a number: got no error")
	}
}

// TestTheSharedContractSchemaCompiles compiles the published common.json as it is, with its x-open, x-known-values and
// x-reader-pattern annotations, which annotate and never narrow.
func TestTheSharedContractSchemaCompiles(t *testing.T) {
	common, err := os.ReadFile(filepath.Join("..", "..", "..", "packages", "contract", "schema", "common.json"))
	if err != nil {
		t.Fatal(err)
	}
	var head struct {
		ID string `json:"$id"`
	}
	if err := json.Unmarshal(common, &head); err != nil || head.ID == "" {
		t.Fatalf("common.json names no $id: %v", err)
	}
	if _, err := schema.Compile(head.ID, common); err != nil {
		t.Fatalf("common.json does not compile: %v", err)
	}
}
