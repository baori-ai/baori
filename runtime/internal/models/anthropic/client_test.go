package anthropic_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/anthropic"
)

const sentinel = "sk-ant-SENTINEL-0000"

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
	header.Set("request-id", "req_1")
	text := s.body
	if text == "" {
		text = "echo " + req.Header.Get("x-api-key")
	}
	return &http.Response{StatusCode: s.status, Header: header, Body: io.NopCloser(strings.NewReader(text))}, nil
}

const schemaText = `{"type":"object","properties":{"type":{"type":"string"}}}`

func call(s *stub) models.Answer {
	client := anthropic.New(sentinel, s)
	return client.Call(context.Background(), models.Request{
		Model: "claude-haiku-4-5", Prompt: classifyPrompt, Input: map[string]any{"subject": "refund"},
		Schema: json.RawMessage(schemaText), MaxTokens: 256, Quote: "type is missing",
	})
}

const answered = `{"content":[{"type":"tool_use","name":"answer","input":{"type":"refund"}}],` +
	`"stop_reason":"tool_use","usage":{"input_tokens":120,"output_tokens":9}}`

func TestAC15AnAnsweredCallIsAForcedToolCallToTheFixedHostOnly(t *testing.T) {
	s := &stub{status: 200, body: answered}
	answer := call(s)
	if answer.Outcome != models.OutcomeAnswered || answer.TokensIn != 120 || answer.TokensOut != 9 ||
		answer.RequestID != "req_1" {
		t.Fatalf("answer %+v", answer)
	}
	if output, _ := answer.Output.(map[string]any); output["type"] != "refund" {
		t.Fatalf("output %v", answer.Output)
	}
	if s.request.URL.String() != "https://api.anthropic.com/v1/messages" ||
		s.request.Header.Get("anthropic-version") != anthropic.Version ||
		s.request.Header.Get("x-api-key") != sentinel {
		t.Fatalf("request %s %v", s.request.URL, s.request.Header)
	}
	checkForcedTool(t, s)
}

func checkForcedTool(t *testing.T, s *stub) {
	t.Helper()
	choice, _ := s.sent["tool_choice"].(map[string]any)
	tools, _ := s.sent["tools"].([]any)
	first, _ := tools[0].(map[string]any)
	if choice["type"] != "tool" || choice["name"] != "answer" || first["input_schema"] == nil {
		t.Fatalf("sent %v", s.sent)
	}
	messages, _ := s.sent["messages"].([]any)
	if text, _ := json.Marshal(messages); !strings.Contains(string(text), "type is missing") {
		t.Fatalf("the retry must quote the schema error, sent %s", text)
	}
}

func TestFR4AnAnswerCutAtMaxTokensOrWithNoToolCallIsInvalid(t *testing.T) {
	cutOff := strings.Replace(answered, `"tool_use","usage"`, `"max_tokens","usage"`, 1)
	if answer := call(&stub{status: 200, body: cutOff}); answer.Outcome != models.OutcomeInvalid ||
		answer.TokensOut != 9 {
		t.Fatalf("a cut answer %+v", answer)
	}
	empty := `{"content":[{"type":"text"}],"usage":{"input_tokens":3,"output_tokens":1}}`
	if answer := call(&stub{status: 200, body: empty}); answer.Outcome != models.OutcomeInvalid {
		t.Fatalf("an answer with no tool call %+v", answer)
	}
	if answer := call(&stub{status: 200, body: "not json"}); answer.Outcome != models.OutcomeTransient {
		t.Fatalf("a body that is not JSON %+v", answer)
	}
}

func TestFR4AStatusIsTransientOrARefusalAndNeverCarriesTheBody(t *testing.T) {
	cases := map[int]string{
		429: models.OutcomeTransient, 500: models.OutcomeTransient, 502: models.OutcomeTransient,
		503: models.OutcomeTransient, 529: models.OutcomeTransient, 504: models.OutcomeTransient,
		400: models.OutcomeRefused, 401: models.OutcomeRefused, 403: models.OutcomeRefused,
		404: models.OutcomeRefused, 413: models.OutcomeRefused,
	}
	for status, want := range cases {
		answer := call(&stub{status: status, header: http.Header{"Retry-After": {"7"}}})
		if answer.Outcome != want || strings.Contains(answer.Reason, sentinel) || strings.Contains(answer.Reason, "echo") {
			t.Errorf("%d: %+v", status, answer)
		}
		if status == 429 && answer.RetryAfter != 7*time.Second {
			t.Errorf("429 retry-after %v", answer.RetryAfter)
		}
	}
	if answer := call(&stub{status: 429, header: http.Header{"Retry-After": {"soon"}}}); answer.RetryAfter != 0 {
		t.Errorf("an unreadable retry-after %v", answer.RetryAfter)
	}
}

func TestFR4AFailedConnectionIsTransientAndADeadlineIsATimeout(t *testing.T) {
	if answer := call(&stub{err: errors.New("connection reset " + sentinel)}); answer.Outcome != models.OutcomeTransient ||
		strings.Contains(answer.Reason, sentinel) {
		t.Fatalf("reset %+v", answer)
	}
	if answer := call(&stub{err: context.DeadlineExceeded}); answer.Outcome != models.OutcomeTimeout {
		t.Fatalf("deadline %+v", answer)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := anthropic.New(sentinel, &stub{err: errors.New("cancelled")})
	cancelled := client.Call(ctx, models.Request{Model: "m", Schema: json.RawMessage(schemaText)})
	if cancelled.Outcome != models.OutcomeTimeout {
		t.Fatalf("cancelled %+v", cancelled)
	}
	unsent := client.Call(context.Background(), models.Request{Input: func() {}})
	if unsent.Outcome != models.OutcomeRefused {
		t.Fatalf("an input that does not encode %+v", unsent)
	}
}

// Proves AC-27.
func TestAC27TheSystemPromptAndTheToolDefinitionCarryCacheControlAndNothingElseDoes(t *testing.T) {
	s := &stub{status: 200, body: answered}
	call(s)
	system, _ := s.sent["system"].([]any)
	block, _ := system[0].(map[string]any)
	tools, _ := s.sent["tools"].([]any)
	spec, _ := tools[0].(map[string]any)
	if len(system) != 1 || block["text"] != "Classify." || !ephemeral(block) || !ephemeral(spec) {
		t.Fatalf("system %v, tools %v", system, tools)
	}
	raw, _ := json.Marshal(s.sent)
	if strings.Count(string(raw), "cache_control") != 2 {
		t.Fatalf("cache_control is marked elsewhere: %s", raw)
	}
}

func ephemeral(part map[string]any) bool {
	control, _ := part["cache_control"].(map[string]any)
	return control["type"] == "ephemeral"
}

func TestAStepWithNoPromptSendsNoSystemBlock(t *testing.T) {
	s := &stub{status: 200, body: answered}
	client := anthropic.New(sentinel, s)
	client.Call(context.Background(), models.Request{Model: "m", Input: map[string]any{}, MaxTokens: 1})
	if _, ok := s.sent["system"]; ok {
		t.Fatalf("a step with no prompt sent %v", s.sent["system"])
	}
}

// Proves AC-26.
func TestAC26CacheWriteAndReadTokensAreReadFromTheUsage(t *testing.T) {
	s := &stub{status: 200, body: `{"content":[{"type":"tool_use","name":"answer","input":{"type":"refund"}}],` +
		`"stop_reason":"tool_use","usage":{"input_tokens":20,"output_tokens":9,` +
		`"cache_creation_input_tokens":300,"cache_read_input_tokens":1200}}`}
	answer := call(s)
	if answer.TokensIn != 20 || answer.CacheWrite != 300 || answer.CacheRead != 1200 {
		t.Fatalf("answer %+v", answer)
	}
}
