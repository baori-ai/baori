package statements

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector"
)

func declaredRows(status string) json.RawMessage {
	return json.RawMessage(`{"type":"object","additionalProperties":false,"required":["rows","rowCount"],` +
		`"properties":{"rowCount":{"type":"integer","minimum":0},"rows":{"type":"array","maxItems":2,"items":{` +
		`"type":"object","additionalProperties":false,"properties":{"id":{"type":"integer"},` +
		`"status":{"type":"` + status + `"}}}}}}`)
}

func TestAC44AStatementAnswerIsCheckedAgainstItsDeclaredOutputAndOneOffItIsRefusedAsUnknown(t *testing.T) {
	executor := rig(openRows(), rigURL)
	live := &connector.Live{Statements: executor}
	tool := findTool()
	tool.Output = declaredRows("string")
	answer, err := live.Call(context.Background(), tool, map[string]any{colStatus: valueOpen})
	if err != nil || answer.(map[string]any)["rowCount"] != 2 {
		t.Fatalf("a result in its declared output passes, got %v and %v", answer, err)
	}
	tool.Output = declaredRows("integer")
	answer, err = live.Call(context.Background(), tool, map[string]any{colStatus: valueOpen})
	var failure *connector.Failure
	if !errors.Is(err, connector.ErrAnswer) || errors.As(err, &failure) || answer != nil {
		t.Fatalf("a result off its declared output is refused with an unknown outcome, got %v and %v", answer, err)
	}
}
