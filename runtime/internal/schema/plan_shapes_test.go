package schema_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/schema"
)

func TestUnevaluatedPropertiesKnowsFieldsFromSiblingsAllOfAndRef(t *testing.T) {
	document := `{"$defs":{"base":{"properties":{"a":{}}}},"allOf":[{"$ref":"#/$defs/base"},{"properties":{"b":{}}}],` +
		`"properties":{"c":{}},"unevaluatedProperties":false}`
	s, err := schema.Compile("", []byte(document))
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if got := s.Validate(decoded(t, `{"a":1,"b":2,"c":3}`)); len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}
	got := s.Validate(decoded(t, `{"a":1,"d":4}`))
	if len(got) != 1 || got[0].Named() != "/d is 4, it is not allowed" {
		t.Errorf("got %v", got)
	}
	if got := s.Validate(decoded(t, `1`)); len(got) != 0 {
		t.Errorf("got %v on a number, want none", got)
	}
}

func TestUnevaluatedPropertiesFollowsARepeatedRefAndAnotherDocument(t *testing.T) {
	other := `{"$id":"https://x/o.json","properties":{"far":{}}}`
	first := `{"$id":"https://x/m.json","$defs":{"a":{"properties":{"a":{}}}},` +
		`"allOf":[{"$ref":"#/$defs/a"},{"$ref":"#/$defs/a"},{"$ref":"o.json"}],"unevaluatedProperties":false}`
	s, err := schema.Compile("", []byte(first), []byte(other))
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if got := s.Validate(decoded(t, `{"a":1,"far":2}`)); len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}
}

func TestAnyOtherFormOfUnevaluatedPropertiesIsACompileError(t *testing.T) {
	cases := []struct {
		name   string
		schema string
	}{
		{"true", `{"unevaluatedProperties":true}`},
		{"a schema", `{"unevaluatedProperties":{"type":"string"}}`},
		{"beside oneOf", `{"oneOf":[{"properties":{"a":{}}}],"unevaluatedProperties":false}`},
		{"beside anyOf behind a ref", `{"$defs":{"a":{"anyOf":[{}]}},"$ref":"#/$defs/a","unevaluatedProperties":false}`},
		{"beside if in allOf", `{"allOf":[{"if":{}}],"unevaluatedProperties":false}`},
		{"properties not an object", `{"properties":1,"unevaluatedProperties":false}`},
		{"allOf not a list", `{"allOf":1,"unevaluatedProperties":false}`},
		{"allOf of a boolean", `{"allOf":[true],"unevaluatedProperties":false}`},
		{"a ref that is no text", `{"$ref":1,"unevaluatedProperties":false}`},
		{"a ref not a URL", `{"$ref":"%zz","unevaluatedProperties":false}`},
		{"a ref to nothing", `{"$ref":"#/$defs/nope","unevaluatedProperties":false}`},
		{"a ref to a boolean", `{"$defs":{"a":true},"$ref":"#/$defs/a","unevaluatedProperties":false}`},
		{"a ref to another document", `{"$ref":"o.json","unevaluatedProperties":false}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := schema.Compile("", []byte(tc.schema)); err == nil {
				t.Errorf("got no compile error")
			}
		})
	}
}

const taggedBranches = `{"$defs":{"a":{"required":["kind","x"],"properties":{"kind":{"const":"a"},` +
	`"x":{"type":"string"}}},` +
	`"b":{"required":["kind"],"properties":{"kind":{"const":"b"}}}},"oneOf":[{"$ref":"#/$defs/a"},{"$ref":"#/$defs/b"}]}`

func TestAOneOfWithADiscriminatorReportsTheBranchTheValueSelects(t *testing.T) {
	s, err := schema.Compile("", []byte(taggedBranches))
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	cases := []struct {
		name  string
		value string
		want  string
	}{
		{"the picked branch", `{"kind":"a"}`, `the value is missing the required field "x"`},
		{"a problem inside it", `{"kind":"a","x":1}`, `/x is 1, it is not of type string`},
		{"no discriminator", `{}`, `the value is missing the required field "kind"`},
		{"a value no branch has", `{"kind":"c"}`, `/kind is "c", it must be one of "a", "b"`},
		{"not an object", `1`, `the value is 1, it must be an object with the field "kind"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := s.Validate(decoded(t, tc.value))
			if len(got) != 1 || got[0].Named() != tc.want {
				t.Errorf("got %v, want %s", got, tc.want)
			}
		})
	}
	if got := s.Validate(decoded(t, `{"kind":"b"}`)); len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}
}

func TestAOneOfWithoutADiscriminatorStillCounts(t *testing.T) {
	cases := []struct {
		name   string
		schema string
	}{
		{"a boolean branch", `{"oneOf":[true,{"required":["k"],"properties":{"k":{"const":1}}}]}`},
		{"a shared const", `{"oneOf":[{"required":["k"],"properties":{"k":{"const":1}}},` +
			`{"required":["k"],"properties":{"k":{"const":1}}}]}`},
		{"a ref to nothing usable", `{"$defs":{"a":true},"oneOf":[{"$ref":"#/$defs/a"}]}`},
		{"no branches", `{"oneOf":[]}`},
		{"a const not required", `{"oneOf":[{"properties":{"k":{"const":1}}}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := schema.Compile("", []byte(tc.schema))
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			problems := s.Validate(decoded(t, `{"k":1}`))
			for _, problem := range problems {
				if !strings.Contains(problem.Message, "allowed shapes") {
					t.Errorf("got %v, want the count", problem)
				}
			}
		})
	}
}

func TestProblemsComeInTheirStatedOrder(t *testing.T) {
	s, err := schema.Compile("", []byte(`{"items":{"required":["a","b"]}}`))
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	got := s.Validate(decoded(t, `[{"a":1,"b":2},{},{"a":1,"b":2},{"a":1,"b":2},{"a":1,"b":2},{"a":1,"b":2},`+
		`{"a":1,"b":2},{"a":1,"b":2},{"a":1,"b":2},{"a":1,"b":2},{}]`))
	if len(got) != 4 {
		t.Fatalf("got %v", got)
	}
	want := []string{"/1", "/1", "/10", "/10"}
	for i, pointer := range want {
		if got[i].Pointer != pointer {
			t.Errorf("place %d: got %s, want %s", i, got[i].Pointer, pointer)
		}
	}
	if !strings.Contains(got[0].Message, `"a"`) {
		t.Errorf("got %v, want the message order inside one path", got[0])
	}
}

func TestDateTimeIsEnforcedOnlyWithTheFormatsOption(t *testing.T) {
	document := []byte(`{"format":"date-time"}`)
	plain, err := schema.Compile("", document)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if got := plain.Validate("next tuesday"); len(got) != 0 {
		t.Errorf("got %v, want an author's schema not to narrow", got)
	}
	strict, err := schema.CompileWithFormats("", document)
	if err != nil {
		t.Fatalf("compile with formats: %v", err)
	}
	got := strict.Validate("next tuesday")
	if len(got) != 1 || got[0].Named() != `the value is "next tuesday", it is not a date-time` {
		t.Errorf("got %v", got)
	}
}

type dateTimeCase struct {
	text string
	ok   bool
}

func dateTimeCases() []dateTimeCase {
	return []dateTimeCase{
		{"2026-11-04T10:00:00Z", true},
		{"2026-11-04t10:00:00z", true},
		{"2026-11-04 10:00:00Z", true},
		{"2026-11-04T10:00:00.5+01:00", true},
		{"2026-11-04T10:00:00+0100", true},
		{"2026-12-31T23:59:60Z", true},
		{"2026-12-31T22:59:60-01:00", true},
		{"2027-01-01T00:29:60+00:30", true},
		{"2024-02-29T10:00:00Z", true},
		{"2000-02-29T10:00:00Z", true},
		{"1900-02-29T10:00:00Z", false},
		{"2026-02-29T10:00:00Z", false},
		{"2026-13-04T10:00:00Z", false},
		{"2026-00-04T10:00:00Z", false},
		{"2026-11-00T10:00:00Z", false},
		{"2026-11-04T10:00:00", false},
		{"2026-11-04T24:00:00Z", false},
		{"2026-11-04T10:60:00Z", false},
		{"2026-11-04T10:00:60Z", false},
		{"2026-11-04T10:00:00+24:00", false},
		{"2026-11-04T10:00:00+01:60", false},
		{"2026-11-04TT10:00:00Z", false},
		{"2026-11-04", false},
		{"next tuesday", false},
	}
}

func TestDateTimeReadsWhatAjvFormatsReads(t *testing.T) {
	strict, err := schema.CompileWithFormats("", []byte(`{"format":"date-time"}`))
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	for _, tc := range dateTimeCases() {
		t.Run(tc.text, func(t *testing.T) {
			if got := len(strict.Validate(tc.text)) == 0; got != tc.ok {
				t.Errorf("got %v, want %v", got, tc.ok)
			}
		})
	}
	ignored, err := schema.CompileWithFormats("", []byte(`{"format":"email"}`))
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if got := ignored.Validate("nope"); len(got) != 0 {
		t.Errorf("got %v, want another format left as it is", got)
	}
}

func TestOnlyANamedProblemHoldsTheValue(t *testing.T) {
	s, err := schema.Compile("", []byte(`{"type":"number"}`))
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	got := s.Validate("secret")
	if len(got) != 1 {
		t.Fatalf("got %v", got)
	}
	expected := []struct{ got, want string }{
		{got[0].String(), "the value is not of type number"},
		{got[0].Named(), `the value is "secret", it is not of type number`},
	}
	for _, tc := range expected {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}
