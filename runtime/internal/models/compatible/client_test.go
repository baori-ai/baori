package compatible_test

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
	"github.com/baori-ai/baori/runtime/internal/models/compatible"
)

const (
	sentinel = "mistral-SENTINEL-0000"
	base     = "https://api.mistral.ai/v1"
)

type stub struct {
	status int
	body   string
	header http.Header
	err    error
	url    string
	sent   map[string]any
}

func (s *stub) Do(req *http.Request) (*http.Response, error) {
	s.url = req.URL.String()
	data, _ := io.ReadAll(req.Body)
	_ = json.Unmarshal(data, &s.sent)
	if s.err != nil {
		return nil, s.err
	}
	header := s.header
	if header == nil {
		header = http.Header{}
	}
	text := s.body
	if text == "" {
		text = `{"object":"error","message":"echo ` + req.Header.Get("authorization") + `"}`
	}
	return &http.Response{StatusCode: s.status, Header: header, Body: io.NopCloser(strings.NewReader(text))}, nil
}

func request() models.Request {
	return models.Request{
		Model: "mistral-small-2506", Prompt: "Classify.", Input: map[string]any{"subject": "refund"},
		Schema: json.RawMessage(`{"type":"object"}`), MaxTokens: 256,
	}
}

func call(t *testing.T, s *stub) models.Answer {
	t.Helper()
	client, err := compatible.New(base, sentinel, s)
	if err != nil {
		t.Fatal(err)
	}
	return client.Call(context.Background(), request())
}

const mistralAnswer = `{"id":"cmpl-1","object":"chat.completion","model":"mistral-small-2506","choices":[{"index":0,` +
	`"message":{"role":"assistant","content":"","tool_calls":[{"id":"D681PevKs","type":"function","function":` +
	`{"name":"answer","arguments":"{\"type\": \"refund\"}"}}]},"finish_reason":"tool_calls"}],` +
	`"usage":{"prompt_tokens":88,"completion_tokens":7,"total_tokens":95}}`

func TestAC1AForcedToolCallSpeaksTheMistralDialectAtTheBaseAddress(t *testing.T) {
	s := &stub{status: 200, body: mistralAnswer}
	answer := call(t, s)
	if output, _ := answer.Output.(map[string]any); output["type"] != "refund" || answer.TokensIn != 88 {
		t.Fatalf("answer %+v", answer)
	}
	if s.url != base+"/chat/completions" || s.sent["tool_choice"] != "any" || s.sent["max_tokens"] != float64(256) {
		t.Fatalf("sent %v to %s", s.sent, s.url)
	}
	if _, ok := s.sent["max_completion_tokens"]; ok {
		t.Fatalf("a Mistral call must not send max_completion_tokens, sent %v", s.sent)
	}
}

func TestAC4MistralAnswersAreClassifiedRetryableOrFinal(t *testing.T) {
	cases := map[string]struct {
		status  int
		header  http.Header
		outcome string
		wait    time.Duration
	}{
		"rate limited": {
			http.StatusTooManyRequests, http.Header{"Retry-After": {"3"}}, models.OutcomeTransient, 3 * time.Second,
		},
		"server error":      {http.StatusBadGateway, nil, models.OutcomeTransient, 0},
		"unknown parameter": {http.StatusUnprocessableEntity, nil, models.OutcomeRefused, 0},
		"bad request":       {http.StatusBadRequest, nil, models.OutcomeRefused, 0},
		"bad key":           {http.StatusUnauthorized, nil, models.OutcomeRefused, 0},
	}
	for name, c := range cases {
		answer := call(t, &stub{status: c.status, header: c.header})
		if answer.Outcome != c.outcome || answer.RetryAfter != c.wait {
			t.Errorf("%s: got %+v", name, answer)
		}
	}
}

func TestAC4ALengthCutAndALongToolCallIDAreHandled(t *testing.T) {
	cut := `{"choices":[{"finish_reason":"length","message":{"tool_calls":[]}}],"usage":{"prompt_tokens":1,` +
		`"completion_tokens":256}}`
	if answer := call(t, &stub{status: 200, body: cut}); answer.Outcome != models.OutcomeInvalid {
		t.Errorf("a length cut must be invalid, got %+v", answer)
	}
	long := strings.Replace(mistralAnswer, "D681PevKs", "call_"+strings.Repeat("x", 40), 1)
	if answer := call(t, &stub{status: 200, body: long}); answer.Outcome != models.OutcomeAnswered {
		t.Errorf("a tool call id of any length must be read, got %+v", answer)
	}
}

func TestAC5AReflectedKeyNeverReachesTheSentence(t *testing.T) {
	for _, s := range []*stub{
		{status: http.StatusUnauthorized},
		{status: http.StatusBadRequest},
		{err: errors.New("dial failed for Bearer " + sentinel)},
	} {
		answer := call(t, s)
		if strings.Contains(answer.Reason, sentinel) || strings.Contains(answer.Reason, "Bearer") {
			t.Errorf("the sentence carries the key: %q", answer.Reason)
		}
	}
}

func TestAC9AnAnswerWithoutUsageIsCountedAsAnEstimateNeverZero(t *testing.T) {
	missing := strings.Replace(mistralAnswer, `,"usage":{"prompt_tokens":88,"completion_tokens":7,"total_tokens":95}`,
		"", 1)
	answer := call(t, &stub{status: 200, body: missing})
	if !answer.Estimate || answer.TokensOut != 256 || answer.TokensIn == 0 {
		t.Fatalf("a missing usage must be an estimate at the most, got %+v", answer)
	}
}

func TestAC8TheBaseAddressMustBeHTTPSOffThisMachineWithNoUser(t *testing.T) {
	for _, address := range []string{
		"http://models.corp.test/v1", "https://localhost/v1", "https://127.0.0.1:8443/v1", "https://[::1]/v1",
		"https://user:" + sentinel + "@api.mistral.ai/v1", "https://", "::",
	} {
		_, err := compatible.New(address, sentinel, &stub{})
		_, embedErr := compatible.NewEmbedder(address, sentinel, &stub{})
		if err == nil || embedErr == nil || strings.Contains(err.Error(), sentinel) {
			t.Errorf("%s must be refused without the key, got %v %v", address, err, embedErr)
		}
	}
}
