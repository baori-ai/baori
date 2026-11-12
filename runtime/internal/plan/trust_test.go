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
			if got := p.UntrustedInput(); !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
