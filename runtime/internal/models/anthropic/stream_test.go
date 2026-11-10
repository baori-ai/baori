package anthropic_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/anthropic"
)

const (
	classifyPrompt = "Classify."
	answerRefund   = "refund"
)

func frame(event, data string) string {
	return "event: " + event + "\ndata: " + data + "\n\n"
}

func streamHead() string {
	return frame("message_start", `{"type":"message_start","message":{"usage":{"input_tokens":120,`+
		`"cache_read_input_tokens":30,"output_tokens":1}}}`) +
		frame("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use",`+
			`"name":"answer","input":{}}}`) +
		frame("ping", `{"type":"ping"}`) +
		frame("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta",`+
			`"partial_json":"{\"type\": \"re"}}`) +
		frame("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta",`+
			`"partial_json":"fund\"}"}}`)
}

func streamTail() string {
	return frame("content_block_stop", `{"type":"content_block_stop","index":0}`) +
		frame("message_delta", `{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":9}}`) +
		frame("message_stop", `{"type":"message_stop"}`)
}

func streamCall(s *stub) (models.Answer, []string) {
	var pieces []string
	answer := anthropic.New(sentinel, s).Call(context.Background(), models.Request{
		Model: "claude-haiku-4-5", Prompt: classifyPrompt, Input: map[string]any{"subject": "a refund"},
		Schema: json.RawMessage(schemaText), MaxTokens: 256,
		OnText: func(text string) { pieces = append(pieces, text) },
	})
	return answer, pieces
}

// Proves AC-31.
func TestAC31AnAnthropicStreamHandsOnTheAnswerTextInOrderAndNothingElse(t *testing.T) {
	s := &stub{status: 200, body: streamHead() + streamTail()}
	answer, pieces := streamCall(s)
	if s.sent["stream"] != true {
		t.Fatalf("a streamed call must ask for a stream, sent %v", s.sent["stream"])
	}
	if answer.Outcome != models.OutcomeAnswered || answer.TokensIn != 120 || answer.TokensOut != 9 ||
		answer.CacheRead != 30 {
		t.Fatalf("answer %+v", answer)
	}
	onlyAnswerText(t, pieces, answer)
}

func onlyAnswerText(t *testing.T, pieces []string, answer models.Answer) {
	t.Helper()
	joined := strings.Join(pieces, "")
	output, _ := answer.Output.(map[string]any)
	if joined != `{"type": "refund"}` || output["type"] != answerRefund {
		t.Fatalf("joined %q, output %v", joined, answer.Output)
	}
	for _, piece := range pieces {
		if strings.Contains(piece, sentinel) || strings.Contains(piece, "content_block") {
			t.Fatalf("a piece carries more than answer text: %q", piece)
		}
	}
}

// Proves AC-32.
func TestAC32AnAnthropicStreamThatBreaksHalfwayIsATimeoutCountedAtItsMost(t *testing.T) {
	answer, pieces := streamCall(&stub{status: 200, body: streamHead()})
	if answer.Outcome != models.OutcomeTimeout || answer.Reason != models.ErrStreamBroken.Error() {
		t.Fatalf("answer %+v", answer)
	}
	if len(pieces) != 2 || strings.Contains(answer.Reason, sentinel) {
		t.Fatalf("pieces %v, reason %q", pieces, answer.Reason)
	}
	withUsage := streamHead() + frame("message_delta", `{"type":"message_delta","delta":{},"usage":{"output_tokens":4}}`)
	counted, _ := streamCall(&stub{status: 200, body: withUsage})
	if counted.Outcome != models.OutcomeTransient || counted.TokensOut != 4 {
		t.Fatalf("a break after the usage frame counts what was used, got %+v", counted)
	}
}

// Proves AC-31.
func TestAC31AnAnthropicStreamErrorOrBadFrameCarriesNoBody(t *testing.T) {
	for name, body := range map[string]string{
		"error":    streamHead() + frame("error", `{"type":"error","error":{"message":"echo `+sentinel+`"}}`),
		"not json": "data: echo " + sentinel + "\n\n",
		"cut":      strings.Replace(streamHead()+streamTail(), `"tool_use"},"usage"`, `"max_tokens"},"usage"`, 1),
		"no tool":  frame("message_start", `{"type":"message_start","message":{"usage":{}}}`) + streamTail(),
	} {
		answer, _ := streamCall(&stub{status: 200, body: body})
		if answer.Outcome == models.OutcomeAnswered || strings.Contains(answer.Reason, sentinel) {
			t.Fatalf("%s: %+v", name, answer)
		}
	}
}
