package openai_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/openai"
)

const openaiStream = `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"answer",` +
	`"arguments":""}}]}}]}` + "\n\n" +
	`data: {"choices":[{"delta":{"tool_calls":[{"index":0,` +
	`"function":{"arguments":"{\"type\": \"re"}}]}}]}` + "\n\n" +
	`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"fund\"}"}}]},` +
	`"finish_reason":"tool_calls"}]}` + "\n\n" +
	`data: {"choices":[],"usage":{"prompt_tokens":120,"completion_tokens":9}}` + "\n\n" +
	`data: [DONE]` + "\n\n"

// Proves AC-31.
func TestAC31AnOpenAIStreamHandsOnTheArgumentsInOrderAndNoKey(t *testing.T) {
	s := &stub{status: 200, body: openaiStream}
	var pieces []string
	answer := openai.New(sentinel, s).Call(context.Background(), models.Request{
		Model: "gpt-5-mini-2025-08-07", Input: map[string]any{}, Schema: json.RawMessage(`{"type":"object"}`),
		MaxTokens: 256, OnText: func(text string) { pieces = append(pieces, text) },
	})
	if s.sent["stream"] != true || s.sent["stream_options"] == nil {
		t.Fatalf("a streamed call asks for a stream with its usage, sent %v", s.sent)
	}
	if answer.Outcome != models.OutcomeAnswered || answer.TokensIn != 120 || answer.TokensOut != 9 {
		t.Fatalf("answer %+v", answer)
	}
	if strings.Join(pieces, "") != `{"type": "refund"}` {
		t.Fatalf("pieces %q", pieces)
	}
	for _, piece := range pieces {
		if strings.Contains(piece, sentinel) {
			t.Fatal("a piece carries the key")
		}
	}
}
