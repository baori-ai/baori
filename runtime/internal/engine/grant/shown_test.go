package grant_test

import (
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	pinTool   = "tracker/pin-issue"
	hidden    = "[secret removed]"
	pinSchema = `{"type":"object","properties":{"note":{"type":"string"},"code":{"type":"string","dataClass":"secret"},` +
		`"owners":{"type":"array","items":{"type":"object","properties":{"pin":{"dataClass":"secret"}}}},` +
		`"labels":{"type":"array"}}}`
	wholeSchema = `{"type":"string","dataClass":"secret"}`
)

func pinTools(input string) *connections.Tools {
	return &connections.Tools{Format: connections.ToolsFormat, Tools: map[string]connections.Tool{
		pinTool: {
			Connection: tracker, Source: connections.SourceMCP, Access: plan.AccessWrite, Input: json.RawMessage(input),
		},
	}}
}

func shown(t *testing.T, tools *connections.Tools, tool string, input any) string {
	t.Helper()
	data, err := json.Marshal(grant.ShownInput(tools, &plan.Step{Tool: tool}, input))
	if err != nil {
		t.Fatalf("encoding what is shown: %v", err)
	}
	return string(data)
}

func TestAc34AnInputIsShownWithoutTheValuesItsSchemaMarksSecret(t *testing.T) {
	input := map[string]any{
		"note": "Printer", "code": "1234", "more": 1, "labels": []any{"a"},
		"owners": []any{map[string]any{"pin": "9", "who": "Sara"}, "plain"},
	}
	want := `{"code":"` + hidden + `","labels":["a"],"more":1,"note":"Printer",` +
		`"owners":[{"pin":"` + hidden + `","who":"Sara"},"plain"]}`
	if got := shown(t, pinTools(pinSchema), pinTool, input); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	if got := shown(t, pinTools(wholeSchema), pinTool, "1234"); got != `"`+hidden+`"` {
		t.Fatalf("an input that is secret whole is left out whole, got %s", got)
	}
}

func TestAc34AnInputIsShownWholeWhenNoSchemaOfAConnectorToolCoversIt(t *testing.T) {
	input := map[string]any{"code": "1234"}
	whole := `{"code":"1234"}`
	cases := map[string]struct {
		tools *connections.Tools
		tool  string
	}{
		"a tool the project wrote":     {pinTools(pinSchema), "issue-refund"},
		"a tool the build never made":  {pinTools(pinSchema), "tracker/other"},
		"no tools table":               {nil, pinTool},
		"a schema that cannot be read": {pinTools(`{`), pinTool},
		"a schema that marks no field": {pinTools(`{"type":"object"}`), pinTool},
	}
	for name, tc := range cases {
		if got := shown(t, tc.tools, tc.tool, input); got != whole {
			t.Fatalf("%s: got %s, want %s", name, got, whole)
		}
	}
}

func TestAc34TheSourceOfAnAnswerIsLiveOrOneOfTheThreeAWorkerMayGive(t *testing.T) {
	for _, stated := range []string{grant.SourceRecorded, grant.SourceExample, grant.SourceFake} {
		if got := grant.Source(false, stated); got != stated {
			t.Fatalf("on fakes %s is taken, got %q", stated, got)
		}
		if got := grant.Source(true, stated); got != grant.SourceLive {
			t.Fatalf("a live answer is live whatever is stated, got %q", got)
		}
	}
	for _, stated := range []string{"", grant.SourceLive, "made up"} {
		if got := grant.Source(false, stated); got != "" {
			t.Fatalf("on fakes %q is no source a worker may give, got %q", stated, got)
		}
	}
}
