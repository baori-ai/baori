package plan_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

func TestAc2RulingAUntrustedInputListsEachStampedPath(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  []string
	}{
		{
			"stamped fields", `{"type":"object","properties":{"id":{"type":"string"},` +
				`"body":{"type":"string","untrusted":true},"order":{"type":"object","properties":` +
				`{"note":{"type":"string","untrusted":true},"total":{"type":"number"}}}}}`,
			[]string{"input.body", "input.order.note"},
		},
		{"nothing stamped", `{"type":"object","properties":{"id":{"type":"string","format":"uuid"}}}`, nil},
		{
			"a field behind a reference", `{"type":"object","properties":{"next":{"$ref":"#/$defs/x"}}}`,
			[]string{"input.next"},
		},
		{"no schema", ``, []string{"input"}},
		{"a schema that is not an object", `true`, []string{"input"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := plan.Plan{Input: json.RawMessage(tc.input)}
			if got := p.UntrustedInput(nil); !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAc68RulingATrustsAnIdFormatOnlyWhenTheValueMeetsIt(t *testing.T) {
	schema := `{"type":"object","properties":{"id":{"type":"string","format":"uuid"},` +
		`"other":{"type":"string","format":"date"},"ids":{"type":"array","items":{"type":"string","format":"ulid"}},` +
		`"maybe":{"anyOf":[{"type":"string","format":"nanoid"},{"type":"null"}]},` +
		`"tags":{"type":"object","additionalProperties":{"type":"string","format":"xid"}},` +
		`"both":{"allOf":[{"type":"string","format":"cuid"}]},"sub":{"type":"object","properties":` +
		`{"g":{"type":"string","format":"guid"},"k":{"type":"string","format":"ksuid"},` +
		`"c":{"type":"string","format":"cuid2"}}}}}`
	p := plan.Plan{Input: json.RawMessage(schema)}
	good := map[string]any{
		"id": "123e4567-e89b-42d3-a456-426614174000", "other": nil, "ids": []any{"01ARZ3NDEKTSV4RRFFQ69G5FAV"},
		"maybe": "V1StGXR8_Z5jdHi6B-myT", "tags": map[string]any{"a": "9m4e2mr0ui3e8a215n4g"},
		"both": "cjld2cjxh0000qzrmn831i7rn", "sub": map[string]any{
			"g": "123E4567-E89B-12D3-A456-426614174000", "k": "0ujtsYcgvSTl8PAuAdqWYSMnLOv", "c": "tz4a98xxat96iws9zmbrgj3a",
		},
	}
	if got := p.UntrustedInput(good); got != nil {
		t.Fatalf("well formed ids: got %v, want none untrusted", got)
	}
	bad := map[string]any{
		"id": "not a uuid", "other": "2026-01-01", "ids": []any{"01ARZ3NDEKTSV4RRFFQ69G5FAV", "drop table"},
		"maybe": "free text here", "tags": map[string]any{"a": "x y"}, "both": "hello",
		"sub": map[string]any{"g": "nope", "k": "short", "c": "Upper Case"},
	}
	want := []string{
		"input.both", "input.id", "input.ids", "input.maybe", "input.other", "input.sub.c", "input.sub.g",
		"input.sub.k", "input.tags",
	}
	if got := p.UntrustedInput(bad); !slices.Equal(got, want) {
		t.Fatalf("ill formed ids: got %v, want %v", got, want)
	}
}
