package connections_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const ticketKey = "ticket"

const commentSchema = `{"type":"object","properties":{"ticket":{"type":"object","properties":{"comment":{` +
	`"type":"object","properties":{"body":{"type":"string"},"public":{"type":"boolean","default":false,"oneOf":[` +
	`{"const":false,"title":"internal note"},{"const":true,"title":"public reply to the customer"}]}}}}}}}`

func commentTools(source, access string) *connections.Tools {
	return &connections.Tools{Format: 1, Tools: map[string]connections.Tool{
		"desk/add-comment": {Connection: "desk", Source: source, Access: access, Input: json.RawMessage(commentSchema)},
	}}
}

func commentStep() *plan.Step {
	return &plan.Step{ID: "comment", Kind: plan.KindTool, Tool: "desk/add-comment", Access: plan.AccessWrite}
}

func comment(public ...bool) map[string]any {
	inner := map[string]any{"body": "Thanks"}
	for _, flag := range public {
		inner["public"] = flag
	}
	return map[string]any{ticketKey: map[string]any{"comment": inner}}
}

func TestAC19APackageWriteGetsItsSchemaDefaultsFilledBeforeItIsBound(t *testing.T) {
	filled := commentTools(connections.SourcePackage, "write").Filled(commentStep(), comment())
	if !reflect.DeepEqual(filled, comment(false)) {
		t.Fatalf("the filled input is %v", filled)
	}
}

func TestAC19AGivenFlagIsKeptAndNoOtherToolOrStepIsFilled(t *testing.T) {
	tools := commentTools(connections.SourcePackage, "write")
	if got := tools.Filled(commentStep(), comment(true)); !reflect.DeepEqual(got, comment(true)) {
		t.Errorf("a given flag became %v", got)
	}
	for name, table := range map[string]*connections.Tools{
		"an openapi tool": commentTools(connections.SourceOpenAPI, "write"),
		"a package read":  commentTools(connections.SourcePackage, "read"),
		"a nil table":     nil,
	} {
		if got := table.Filled(commentStep(), comment()); !reflect.DeepEqual(got, comment()) {
			t.Errorf("%s was filled: %v", name, got)
		}
	}
	if got := tools.Filled(nil, comment()); !reflect.DeepEqual(got, comment()) {
		t.Errorf("no step was filled: %v", got)
	}
	if got := tools.Filled(commentStep(), "text"); got != "text" {
		t.Errorf("an input that is no object became %v", got)
	}
}

func TestAC19TheShownValuesGainThePlainLabelOfTheCommentKind(t *testing.T) {
	tools := commentTools(connections.SourcePackage, "write")
	shows := map[string]any{ticketKey: 7.0}
	for flag, label := range map[bool]string{false: "internal note", true: "public reply to the customer"} {
		got := tools.Labelled(commentStep(), shows, comment(flag))
		want := map[string]any{ticketKey: 7.0, "baori.ticket.comment.public": label}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("public %v shows %v", flag, got)
		}
	}
	if len(shows) != 1 {
		t.Errorf("the shown values were changed in place: %v", shows)
	}
}

func TestAC19AWriteWithNoLabelledValueKeepsItsShownValuesAsTheyAre(t *testing.T) {
	tools := commentTools(connections.SourcePackage, "write")
	if got := tools.Labelled(commentStep(), nil, comment()); got != nil {
		t.Errorf("a comment with no flag shows %v", got)
	}
	if got := tools.Labelled(nil, nil, comment(true)); got != nil {
		t.Errorf("an approval with no bound write shows %v", got)
	}
}

func TestAC19DefaultsFillEveryObjectTheInputGivesAndLeaveOutTheRest(t *testing.T) {
	if got := connections.Defaults(json.RawMessage(commentSchema), comment()); !reflect.DeepEqual(got, comment(false)) {
		t.Errorf("the defaults gave %v", got)
	}
	if got := connections.Defaults(json.RawMessage(commentSchema), map[string]any{}); len(got) != 0 {
		t.Errorf("an input with no ticket gained %v", got)
	}
}

func TestAC19AnApprovalThatShowsNothingStillShowsTheLabel(t *testing.T) {
	got := commentTools(connections.SourcePackage, "write").Labelled(commentStep(), nil, comment(false))
	if !reflect.DeepEqual(got, map[string]any{"baori.ticket.comment.public": "internal note"}) {
		t.Errorf("an approval with no shown values shows %v", got)
	}
}

const typeKey = "associationTypeId"

func TestAC34ANoteAssociationInAListGetsItsDefaultsFilledAndAGivenValueKept(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","properties":{"associations":{"type":"array","items":{` +
		`"type":"object","properties":{"to":{"type":"object"},"types":{"type":"array",` +
		`"default":[{"associationTypeId":202}]}}}}}}`)
	given := map[string]any{"associations": []any{
		map[string]any{"to": map[string]any{"id": "501"}},
		map[string]any{"to": map[string]any{"id": "801"}, "types": []any{map[string]any{typeKey: 214}}},
		"not an object",
	}}
	filled := connections.Defaults(schema, given)["associations"].([]any)
	first, _ := filled[0].(map[string]any)
	second, _ := filled[1].(map[string]any)
	if !reflect.DeepEqual(first["types"], []any{map[string]any{typeKey: float64(202)}}) {
		t.Errorf("the left-out association type is %v", first["types"])
	}
	if !reflect.DeepEqual(second["types"], []any{map[string]any{typeKey: 214}}) {
		t.Errorf("the given association type became %v", second["types"])
	}
	if filled[2] != "not an object" {
		t.Errorf("a list value that is no object became %v", filled[2])
	}
	if _, touched := given["associations"].([]any)[0].(map[string]any)["types"]; touched {
		t.Error("the given input was changed in place")
	}
}
