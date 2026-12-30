package schematest_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/schema"
	"github.com/baori-ai/baori/runtime/internal/schema/schematest"
)

const contractRoot = "../../../../packages/contract"

func contractFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS(contractRoot), name)
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return data
}

func eventCheck(t *testing.T) *schematest.Events {
	t.Helper()
	check, err := schematest.CompileEvents(contractFile(t, "schema/events.json"), contractFile(t, "schema/plan.json"))
	if err != nil {
		t.Fatalf("compiling the check: %v", err)
	}
	return check
}

func decoded(t *testing.T, text string) map[string]any {
	t.Helper()
	var event map[string]any
	if err := json.Unmarshal([]byte(text), &event); err != nil {
		t.Fatalf("decoding %s: %v", text, err)
	}
	return event
}

// oneOfEachType is one valid event of each type in events.json.
func oneOfEachType() map[string]string {
	const head = `"timestamp":1,"runId":"r"`
	const step = `"step":{"id":"a","path":"a","kind":"tool"}`
	return map[string]string{
		"RUN_STARTED": `{"type":"RUN_STARTED",` + head + `,"threadId":"t","agent":"a","version":"1","mode":"fakes",` +
			`"actor":{"kind":"dev"}}`,
		"RUN_FINISHED":         `{"type":"RUN_FINISHED",` + head + `,"outcome":"completed"}`,
		"RUN_ERROR":            `{"type":"RUN_ERROR",` + head + `,"message":"m"}`,
		"STEP_STARTED":         `{"type":"STEP_STARTED",` + head + `,"stepName":"a",` + step + `}`,
		"STEP_FINISHED":        `{"type":"STEP_FINISHED",` + head + `,"stepName":"a",` + step + `,"status":"done"}`,
		"TOOL_CALL_START":      `{"type":"TOOL_CALL_START",` + head + `,"toolCallId":"i","toolCallName":"n"}`,
		"TOOL_CALL_ARGS":       `{"type":"TOOL_CALL_ARGS",` + head + `,"toolCallId":"i","delta":"{}"}`,
		"TOOL_CALL_END":        `{"type":"TOOL_CALL_END",` + head + `,"toolCallId":"i"}`,
		"TOOL_CALL_RESULT":     `{"type":"TOOL_CALL_RESULT",` + head + `,"toolCallId":"i","messageId":"m","content":"{}"}`,
		"TEXT_MESSAGE_START":   `{"type":"TEXT_MESSAGE_START",` + head + `,"messageId":"m","role":"assistant"}`,
		"TEXT_MESSAGE_CONTENT": `{"type":"TEXT_MESSAGE_CONTENT",` + head + `,"messageId":"m","delta":"d"}`,
		"TEXT_MESSAGE_END":     `{"type":"TEXT_MESSAGE_END",` + head + `,"messageId":"m"}`,
		"STATE_SNAPSHOT":       `{"type":"STATE_SNAPSHOT",` + head + `,"snapshot":{}}`,
		"CUSTOM":               `{"type":"CUSTOM",` + head + `,"name":"approval.skipped","value":{}}`,
	}
}

func TestEachTypeIsAcceptedAndRefusesAnUnknownField(t *testing.T) {
	check := eventCheck(t)
	for name, text := range oneOfEachType() {
		t.Run(name, func(t *testing.T) {
			event := decoded(t, text)
			if got := check.Validate(event); len(got) != 0 {
				t.Fatalf("got problems %v, want none", got)
			}
			event["unknown"] = 1
			expectOneOn(t, check.Validate(event), "/unknown")
		})
	}
}

func expectOneOn(t *testing.T, problems []schema.Problem, pointer string) {
	t.Helper()
	if len(problems) != 1 || problems[0].Pointer != pointer {
		t.Errorf("got problems %v, want one on %s", problems, pointer)
	}
}

// eventsDoc is what the tests read of events.json: the fields each def declares and what the root shares.
type eventsDoc struct {
	Defs map[string]struct {
		Properties map[string]struct {
			Const string   `json:"const"`
			Enum  []string `json:"enum"`
		} `json:"properties"`
	} `json:"$defs"`
	Properties map[string]any `json:"properties"`
	OneOf      []struct {
		Ref string `json:"$ref"`
	} `json:"oneOf"`
}

// branchFields gives every field any branch declares, and the fields of each type.
func (d eventsDoc) branchFields() (all map[string]bool, byType map[string]map[string]bool) {
	all, byType = map[string]bool{}, map[string]map[string]bool{}
	for _, branch := range d.OneOf {
		def := d.Defs[strings.TrimPrefix(branch.Ref, "#/$defs/")]
		own := map[string]bool{}
		for field := range def.Properties {
			own[field], all[field] = true, true
		}
		fixed := def.Properties["type"]
		for _, name := range append(fixed.Enum, fixed.Const) {
			byType[name] = own
		}
	}
	return all, byType
}

func TestEachTypeRefusesTheFieldsOnlyAnotherTypeDeclares(t *testing.T) {
	check := eventCheck(t)
	var doc eventsDoc
	if err := json.Unmarshal(contractFile(t, "schema/events.json"), &doc); err != nil {
		t.Fatalf("decoding events.json: %v", err)
	}
	all, byType := doc.branchFields()
	refused := 0
	for name, text := range oneOfEachType() {
		event := decoded(t, text)
		for field := range all {
			_, shared := doc.Properties[field]
			if shared || byType[name][field] {
				continue
			}
			mutated := maps.Clone(event)
			mutated[field] = 1
			expectOneOn(t, check.Validate(mutated), "/"+field)
			refused++
		}
	}
	if refused < 100 {
		t.Errorf("got %d refusals, want at least 100 tried", refused)
	}
}

func TestAnUnknownTypeAndAFieldOfNoObjectAreRefused(t *testing.T) {
	check := eventCheck(t)
	if got := check.Validate(decoded(t, `{"type":"NOPE","timestamp":1,"runId":"r"}`)); len(got) == 0 {
		t.Errorf("got no problem on an unknown type, want one")
	}
	if got := check.Validate(1.0); len(got) == 0 {
		t.Errorf("got no problem on a number, want one")
	}
}

func TestEveryRealStreamIsAccepted(t *testing.T) {
	check := eventCheck(t)
	streams, err := filepath.Glob(contractRoot + "/examples/refund/events*.jsonl")
	if err != nil || len(streams) != 2 {
		t.Fatalf("got streams %v, %v, want two", streams, err)
	}
	for _, stream := range streams {
		data, err := os.ReadFile(filepath.Clean(stream))
		if err != nil {
			t.Fatalf("reading %s: %v", stream, err)
		}
		for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
			if got := check.Validate(decoded(t, string(line))); len(got) != 0 {
				t.Errorf("%s: got problems %v on %s, want none", stream, got, line)
			}
		}
	}
}

func TestADocumentThatNamesNoTypeOrDoesNotCompileIsRefused(t *testing.T) {
	cases := []struct{ name, doc string }{
		{"not JSON", `{`},
		{"no oneOf", `{"type":"object"}`},
		{"a branch reaching nothing", `{"oneOf":[{"$ref":"#/$defs/none"}]}`},
		{"a def with no fixed type", `{"$defs":{"a":{"properties":{"type":{}}}},"oneOf":[{"$ref":"#/$defs/a"}]}`},
		{"a keyword the checker does not know", `{"$defs":{"a":{"properties":{"type":{"const":"A"}}}},` +
			`"oneOf":[{"$ref":"#/$defs/a"}],"nope":1}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := schematest.CompileEvents([]byte(tc.doc)); err == nil {
				t.Errorf("got no error, want one")
			}
		})
	}
}

// corpusLine is one mutated event with the verdict of ajv.
type corpusLine struct {
	Event any  `json:"event"`
	Valid bool `json:"valid"`
}

// TestTheCheckAgreesWithAjvOnTheCorpus reads a sample of the corpus here. test/event-check-agreement.test.ts holds the
// sample to ajv and runs this by name on the whole corpus, since only that side has ajv.
func TestTheCheckAgreesWithAjvOnTheCorpus(t *testing.T) {
	path := os.Getenv("BAORI_EVENT_CORPUS")
	if path == "" {
		path = "testdata/agreement.jsonl"
	}
	check := eventCheck(t)
	corpus, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil {
		t.Fatalf("reading the corpus: %v", err)
	}
	for _, text := range bytes.Split(bytes.TrimSpace(corpus), []byte("\n")) {
		var line corpusLine
		if err := json.Unmarshal(text, &line); err != nil {
			t.Fatalf("decoding a corpus line: %v", err)
		}
		if got := check.Validate(line.Event); (len(got) == 0) != line.Valid {
			t.Errorf("ajv says valid is %v, got problems %v on %s", line.Valid, got, text)
		}
	}
}
