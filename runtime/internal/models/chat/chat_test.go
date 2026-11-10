package chat_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/chat"
)

const sentinel = "sk-proj-SENTINEL-0000"

type stub struct {
	status  int
	body    string
	header  http.Header
	err     error
	request *http.Request
	sent    map[string]any
}

func (s *stub) Do(req *http.Request) (*http.Response, error) {
	s.request = req
	data, _ := io.ReadAll(req.Body)
	_ = json.Unmarshal(data, &s.sent)
	if s.err != nil {
		return nil, s.err
	}
	header := s.header
	if header == nil {
		header = http.Header{}
	}
	header.Set("x-request-id", "req_1")
	text := s.body
	if text == "" {
		text = `{"error":{"message":"echo ` + req.Header.Get("authorization") + `"}}`
	}
	return &http.Response{StatusCode: s.status, Header: header, Body: io.NopCloser(strings.NewReader(text))}, nil
}

func call(s *stub) models.Answer {
	answer, _ := (&chat.Client{URL: "https://chat.test/v1", Named: "chat.test", Key: sentinel, Doer: s}).Call(
		context.Background(), models.Request{
			Model: "gpt-5-mini-2025-08-07", Prompt: "Classify.", Input: map[string]any{"subject": "refund"},
			Schema: json.RawMessage(`{"type":"object"}`), MaxTokens: 256, Quote: "type is missing",
		})
	return answer
}

const answered = `{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"function":` +
	`{"name":"answer","arguments":"{\"type\":\"refund\"}"}}]}}],"usage":{"prompt_tokens":120,"completion_tokens":9}}`

// Proves AC-28.
func TestAC28AnAnsweredCallIsAForcedFunctionCallToItsOneAddress(t *testing.T) {
	s := &stub{status: 200, body: answered}
	answer := call(s)
	if output, _ := answer.Output.(map[string]any); output["type"] != "refund" || answer.TokensIn != 120 {
		t.Fatalf("answer %+v", answer)
	}
	choice, _ := s.sent["tool_choice"].(map[string]any)
	function, _ := choice["function"].(map[string]any)
	if s.request.URL.String() != "https://chat.test/v1" || function["name"] != "answer" ||
		s.request.Header.Get("authorization") != "Bearer "+sentinel || s.sent["max_completion_tokens"] != 256.0 {
		t.Fatalf("sent %v to %s", s.sent, s.request.URL)
	}
	messages, _ := s.sent["messages"].([]any)
	if len(messages) != 2 || !strings.Contains(messages[1].(map[string]any)["content"].(string), "type is missing") {
		t.Fatalf("messages %v", messages)
	}
}

// Proves AC-28.
func TestAC28EveryEndingIsClassifiedWithNoBodyAndNoKeyInItsReason(t *testing.T) {
	cases := map[string]struct {
		stub *stub
		want string
	}{
		"rate limited": {&stub{status: 429, header: http.Header{"Retry-After": {"3"}}}, models.OutcomeTransient},
		"server error": {&stub{status: 503}, models.OutcomeTransient},
		"bad key":      {&stub{status: 401}, models.OutcomeRefused},
		"connection":   {&stub{err: errors.New("reset by " + sentinel)}, models.OutcomeTransient},
		"timeout":      {&stub{err: context.DeadlineExceeded}, models.OutcomeTimeout},
		"malformed":    {&stub{status: 200, body: "not json " + sentinel}, models.OutcomeTransient},
		"cut off": {&stub{status: 200, body: `{"choices":[{"finish_reason":"length","message":{}}],` +
			`"usage":{"prompt_tokens":1,"completion_tokens":256}}`}, models.OutcomeInvalid},
		"no call":   {&stub{status: 200, body: `{"choices":[{"finish_reason":"stop","message":{}}]}`}, models.OutcomeInvalid},
		"no choice": {&stub{status: 200, body: `{"choices":[]}`}, models.OutcomeInvalid},
	}
	for name, c := range cases {
		answer := call(c.stub)
		if answer.Outcome != c.want || strings.Contains(answer.Reason, sentinel) || strings.Contains(answer.Reason, "{") {
			t.Errorf("%s: %+v", name, answer)
		}
	}
	if answer := call(&stub{status: 429, header: http.Header{"Retry-After": {"3"}}}); answer.RetryAfter.Seconds() != 3 {
		t.Errorf("retry after %v", answer.RetryAfter)
	}
}

func TestAStepInputThatCannotBeSentIsRefusedBeforeAnyRequest(t *testing.T) {
	s := &stub{status: 200, body: answered}
	answer, _ := (&chat.Client{URL: "https://chat.test", Named: "chat.test", Doer: s}).Call(context.Background(),
		models.Request{Input: func() {}})
	if answer.Outcome != models.OutcomeRefused || s.request != nil {
		t.Fatalf("answer %+v", answer)
	}
}
