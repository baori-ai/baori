package chat_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/chat"
)

func sentWith(t *testing.T, dialect chat.Dialect) map[string]any {
	t.Helper()
	s := &stub{status: 200, body: `{"choices":[]}`}
	client := &chat.Client{URL: "https://" + named + "/v1", Named: named, Doer: s, Dialect: dialect}
	_, _ = client.Call(context.Background(), models.Request{
		Model: "m", Input: map[string]any{}, Schema: json.RawMessage(`{"type":"object"}`), MaxTokens: 64,
	})
	return s.sent
}

func TestAC4TheZeroDialectSendsOpenAIKeysAndTheMistralDialectItsOwn(t *testing.T) {
	openai := sentWith(t, chat.Dialect{})
	if openai["max_completion_tokens"] != float64(64) || openai["max_tokens"] != nil {
		t.Fatalf("the zero dialect sent %v", openai)
	}
	if choice, _ := openai["tool_choice"].(map[string]any); choice["type"] != "function" {
		t.Fatalf("the zero dialect must name the function, sent %v", openai["tool_choice"])
	}
	mistral := sentWith(t, chat.Dialect{MaxTokens: true, ToolChoiceAny: true})
	if mistral["max_tokens"] != float64(64) || mistral["max_completion_tokens"] != nil || mistral["tool_choice"] != "any" {
		t.Fatalf("the Mistral dialect sent %v", mistral)
	}
}
