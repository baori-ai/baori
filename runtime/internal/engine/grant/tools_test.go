package grant_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/grant"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	tracker     = "tracker"
	titleKey    = "title"
	createIssue = "tracker/create-issue"
	titleInput  = `{"type":"object","required":["title"],"additionalProperties":false,` +
		`"properties":{"title":{"type":"string"}}}`
)

func trackerTools() *connections.Tools {
	return &connections.Tools{Format: connections.ToolsFormat, Tools: map[string]connections.Tool{
		createIssue: {
			Connection: tracker, Source: connections.SourceMCP, Access: plan.AccessWrite, Name: "create_issue",
			Input: json.RawMessage(titleInput), Output: json.RawMessage(`{"type":"object"}`),
		},
		"desk/get-ticket":            {Connection: "desk", Source: connections.SourceOpenAPI, Access: read},
		"payments/retrieve-customer": {Connection: "payments", Source: connections.SourcePackage, Access: read},
	}}
}

func connectorStep(tool, connection, access string) *plan.Step {
	return &plan.Step{ID: "create", Kind: plan.KindTool, Tool: tool, Connection: connection, Access: access}
}

type toolCase struct {
	name  string
	tools *connections.Tools
	step  *plan.Step
	input any
	want  string
}

func toolCases() []toolCase {
	good := map[string]any{titleKey: "Printer on fire"}
	return []toolCase{
		{"as compiled", trackerTools(), connectorStep(createIssue, tracker, plan.AccessWrite), good, ""},
		{"a tool the project wrote", nil, connectorStep("lookup-order", "shop", read), nil, ""},
		{
			"a tool the build never compiled", trackerTools(),
			connectorStep("tracker/delete-issue", tracker, plan.AccessWrite), good,
			"tool tracker/delete-issue is not among the compiled tools of connection tracker, so it never runs",
		},
		{
			"a write called as a read", trackerTools(), connectorStep(createIssue, tracker, read), good,
			"the plan runs tool tracker/create-issue as a read, and the build compiled it as a write",
		},
		{
			"another connection's tool", trackerTools(), connectorStep(createIssue, "desk", plan.AccessWrite), good,
			"tool tracker/create-issue belongs to connection tracker, but its step runs on connection desk",
		},
		{
			"no connection on the step", trackerTools(), connectorStep(createIssue, "", plan.AccessWrite), good,
			"but its step runs on no connection",
		},
		{
			"no tools file", nil, connectorStep(createIssue, tracker, plan.AccessWrite), good,
			"the guard holds no tools file. Run baori build and start the guard with --tools",
		},
		{
			"an input the schema refuses", trackerTools(), connectorStep(createIssue, tracker, plan.AccessWrite),
			map[string]any{titleKey: 7},
			"tool tracker/create-issue was given an input its schema refuses: /title",
		},
		{
			"no input for a schema that needs one", trackerTools(),
			connectorStep(createIssue, tracker, plan.AccessWrite), nil,
			"was given an input its schema refuses",
		},
	}
}

func TestAc20AConnectorToolRunsLiveOnlyAsTheBuildCompiledIt(t *testing.T) {
	for _, tc := range toolCases() {
		t.Run(tc.name, func(t *testing.T) {
			err := grant.ToolRefusal(tc.tools, tc.step, tc.input)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("the step must pass, got %v", err)
				}
				return
			}
			if !errors.Is(err, grant.ErrToolRefused) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want a refusal holding %q, got %v", tc.want, err)
			}
		})
	}
}

func TestARefusedInputIsNamedByItsPlaceAndNeverByItsValue(t *testing.T) {
	step := connectorStep(createIssue, tracker, plan.AccessWrite)
	err := grant.ToolRefusal(trackerTools(), step, map[string]any{titleKey: "fake-key", "extra": "fake-key"})
	if err == nil || strings.Contains(err.Error(), "fake-key") {
		t.Fatalf("the refusal must not hold the input's values, got %v", err)
	}
}

func TestAnInputSchemaTheGuardCannotReadRefusesTheTool(t *testing.T) {
	tools := trackerTools()
	broken := tools.Tools[createIssue]
	broken.Input = json.RawMessage(`{"type":7}`)
	tools.Tools[createIssue] = broken
	err := grant.ToolRefusal(tools, connectorStep(createIssue, tracker, plan.AccessWrite), map[string]any{})
	if !errors.Is(err, grant.ErrToolRefused) || !strings.Contains(err.Error(), "cannot be read") {
		t.Fatalf("a schema that does not compile must refuse the tool, got %v", err)
	}
}

func TestAc41AToolOfAnApiDescriptionOrAPackageIsRefusedLiveNamingItsConnection(t *testing.T) {
	cases := map[string]string{"desk/get-ticket": "desk", "payments/retrieve-customer": "payments"}
	for tool, connection := range cases {
		err := grant.ToolRefusal(trackerTools(), connectorStep(tool, connection, read), map[string]any{})
		want := "live HTTP calls are not built yet: tool " + tool + " of connection " + connection +
			" plays on fakes only in this version, so it was not called, no key was read and no host was reached. " +
			"Play it with baori dev"
		if !errors.Is(err, grant.ErrNotBuilt) || err.Error() != want {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}

func TestTD01M6ZFH7QSAReadPinnedAsAWriteIsRefusedAtLoad(t *testing.T) {
	pinnedWrite := connectorStep(createIssue, tracker, read)
	if err := grant.ReadPinnedAsWrite(trackerTools(), pinnedWrite); !errors.Is(err, grant.ErrToolRefused) ||
		!strings.Contains(err.Error(), "tools.json pins it as a write") {
		t.Errorf("got %v, want the read refused", err)
	}
	for _, step := range []*plan.Step{
		connectorStep(createIssue, tracker, plan.AccessWrite),
		connectorStep("lookup-order", "shop", read),
		connectorStep("tracker/delete-issue", tracker, read),
	} {
		if err := grant.ReadPinnedAsWrite(trackerTools(), step); err != nil {
			t.Errorf("%s: got %v", step.Tool, err)
		}
	}
	if err := grant.ReadPinnedAsWrite(nil, pinnedWrite); err != nil {
		t.Errorf("no tools file: got %v", err)
	}
}

func TestAC24AToolTheConnectorDoesNotExpressKeepsItsSentenceAndOneItExpressesRuns(t *testing.T) {
	sentence := errors.New("tool desk/get-ticket of connection desk: its parameter X-Account is a header")
	refuses := func(connections.Tool) error { return sentence }
	err := grant.ExpressedRefusal(trackerTools(), connectorStep("desk/get-ticket", "desk", read), nil, refuses)
	if !errors.Is(err, grant.ErrToolRefused) || !strings.Contains(err.Error(), "X-Account is a header") {
		t.Errorf("a tool not expressed must keep its sentence, got %v", err)
	}
	expresses := func(connections.Tool) error { return nil }
	tools := trackerTools()
	ticket := tools.Tools["desk/get-ticket"]
	ticket.Input = json.RawMessage(`{"type":"object"}`)
	tools.Tools["desk/get-ticket"] = ticket
	if err := grant.ExpressedRefusal(tools, connectorStep("desk/get-ticket", "desk", read), nil, expresses); err != nil {
		t.Errorf("an expressed tool must run, got %v", err)
	}
}

type expressing struct{ err error }

func (e expressing) Expresses(connections.Tool) error { return e.err }

func TestAC19AToolIsCallableOnlyWhenAConnectorCallsItsKind(t *testing.T) {
	ticket := connectorStep("desk/get-ticket", "desk", read)
	issue := connectorStep(createIssue, tracker, plan.AccessWrite)
	good := map[string]any{titleKey: "Printer on fire"}
	if err := grant.Uncallable(nil, trackerTools(), issue, good); !errors.Is(err, grant.ErrToolRefused) ||
		!strings.Contains(err.Error(), "has nothing in this guard that calls it") {
		t.Errorf("with no connector the tool must be refused, got %v", err)
	}
	if err := grant.Uncallable(struct{}{}, trackerTools(), ticket, nil); !errors.Is(err, grant.ErrToolRefused) {
		t.Errorf("a connector that expresses nothing must refuse an API description tool, got %v", err)
	}
	if err := grant.Uncallable(struct{}{}, trackerTools(), issue, good); err != nil {
		t.Errorf("an mcp tool must be callable, got %v", err)
	}
	refused := errors.New("its parameter X-Account is a header")
	if err := grant.Uncallable(expressing{refused}, trackerTools(), ticket, nil); !errors.Is(err, grant.ErrToolRefused) ||
		!strings.Contains(err.Error(), "X-Account") {
		t.Errorf("a tool the connector does not express must keep its sentence, got %v", err)
	}
	gone := connectorStep("tracker/gone", tracker, read)
	if err := grant.Uncallable(expressing{}, trackerTools(), gone, nil); err == nil {
		t.Error("a tool the build never compiled must be refused")
	}
	if grant.ExpressesOf(struct{}{}) != nil || grant.ExpressesOf(expressing{}) == nil {
		t.Error("only a connector that expresses gives a check")
	}
}

func TestAC29TheOutputSchemaIsTheConnectorToolsOrThePlansOwn(t *testing.T) {
	issue := connectorStep(createIssue, tracker, plan.AccessWrite)
	if got := string(grant.OutputSchema(trackerTools(), issue)); got != `{"type":"object"}` {
		t.Errorf("a connector tool's output schema must be the compiled one, got %s", got)
	}
	own := &plan.Step{ID: "lookup", Kind: plan.KindTool, Tool: "lookup-order"}
	own.Output = json.RawMessage(`{"type":"string"}`)
	if got := string(grant.OutputSchema(trackerTools(), own)); got != `{"type":"string"}` {
		t.Errorf("a project tool's output schema must be the plan's, got %s", got)
	}
}
