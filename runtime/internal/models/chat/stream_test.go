package chat_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/chat"
)

const (
	named   = "chat.test"
	address = "https://" + named + "/v1"
	refund  = "refund"
	opened  = `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"answer","arguments":""}}]}}]}`
	piece   = `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"type\":\"refund\"}"}}]}}]}`
	usage   = `data: {"choices":[],"usage":{"prompt_tokens":120,"completion_tokens":9}}`
	ended   = `data: [DONE]`
	stopped = `data: {"choices":[{"finish_reason":"tool_calls","delta":{}}]}`
	cutOff  = `data: {"choices":[{"finish_reason":"length","delta":{}}]}`
)

func stream(ctx context.Context, frames ...string) (models.Answer, bool, []string) {
	s := &stub{status: 200, body: strings.Join(frames, "\n\n") + "\n\n"}
	var pieces []string
	answer, counted := (&chat.Client{URL: address, Named: named, Key: sentinel, Doer: s}).Call(
		ctx, models.Request{
			Model: "gpt-5-mini-2025-08-07", Input: map[string]any{}, Schema: json.RawMessage(`{"type":"object"}`),
			MaxTokens: 256, OnText: func(text string) { pieces = append(pieces, text) },
		})
	return answer, counted, pieces
}

// Proves AC-31.
func TestAC31AStreamedFunctionCallJoinsToTheAnswerWithItsCounts(t *testing.T) {
	answer, counted, pieces := stream(context.Background(), opened, piece, stopped, usage, ended)
	if answer.Outcome != models.OutcomeAnswered || !counted || answer.TokensIn != 120 || answer.TokensOut != 9 {
		t.Fatalf("answer %+v, counted %v", answer, counted)
	}
	if output, _ := answer.Output.(map[string]any); output["type"] != refund || answer.RequestID != "req_1" {
		t.Fatalf("output %v, request %q", answer.Output, answer.RequestID)
	}
	if strings.Join(pieces, "") != `{"type":"refund"}` {
		t.Fatalf("pieces %q", pieces)
	}
}

// Proves AC-31.
func TestAC31AStreamCutAtItsMostTokensOrWithNoAnswerCallIsInvalid(t *testing.T) {
	answer, _, _ := stream(context.Background(), opened, piece, cutOff, ended)
	if answer.Outcome != models.OutcomeInvalid || !strings.Contains(answer.Reason, "cut off") {
		t.Errorf("a cut stream gave %+v", answer)
	}
	if answer, _, pieces := stream(context.Background(), stopped, ended); answer.Outcome != models.OutcomeInvalid ||
		answer.Output != nil || len(pieces) != 0 {
		t.Errorf("a stream with no answer call gave %+v and %q", answer, pieces)
	}
}

// Proves AC-32.
func TestAC32AStreamThatBreaksIsATimeoutUnlessItsUsageArrived(t *testing.T) {
	answer, counted, _ := stream(context.Background(), opened, piece)
	if answer.Outcome != models.OutcomeTimeout || counted {
		t.Errorf("a broken stream with no usage gave %+v, counted %v", answer, counted)
	}
	answer, counted, _ = stream(context.Background(), opened, usage)
	if answer.Outcome != models.OutcomeTransient || !counted || answer.TokensIn != 120 {
		t.Errorf("a broken stream after its usage gave %+v, counted %v", answer, counted)
	}
}

// Proves AC-32.
func TestAC32AStreamThatIsNotJSONOrIsCutOffByItsCallerSaysSoWithNoBody(t *testing.T) {
	if answer, _, _ := stream(context.Background(), `data: {not json`); answer.Outcome != models.OutcomeTransient ||
		!strings.Contains(answer.Reason, "was not JSON") {
		t.Errorf("a stream that is not JSON gave %+v", answer)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if answer, _, _ := stream(ctx, opened); answer.Outcome != models.OutcomeTimeout ||
		answer.Reason != "the call was cut off" {
		t.Errorf("a cancelled stream gave %+v", answer)
	}
}
