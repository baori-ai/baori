// Package anthropic is the guard's adapter for the Anthropic Messages API. It holds the key in memory only, calls the
// one host it fixes, asks for the answer as a forced tool call whose input schema is the step's output schema, and
// classifies every way a call can end without carrying the provider's body or the key into any sentence.
package anthropic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/models"
)

// The host and version this adapter is pinned to. Nothing in config or a step can change them.
const (
	Host    = "api.anthropic.com"
	Version = "2023-06-01"
	url     = "https://" + Host + "/v1/messages"
	tool    = "answer"
	cut     = "max_tokens"
	// mostBody is the most of a success body this adapter reads.
	mostBody = 1 << 20
)

// Doer sends one request. *http.Client satisfies it; the tests give a stub, so no test reaches the network.
type Doer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Client calls the Messages API with one key.
type Client struct {
	key  string
	doer Doer
}

// New returns a client for a key, sending through the doer.
func New(key string, doer Doer) *Client {
	return &Client{key: key, doer: doer}
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type toolSpec struct {
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	InputSchema  json.RawMessage `json:"input_schema"`
	CacheControl *cacheControl   `json:"cache_control,omitempty"`
}

// cacheControl marks the end of a prompt prefix the provider may cache: the system prompt and the tool definition,
// which repeat across a step's calls, and nothing else.
type cacheControl struct {
	Type string `json:"type"`
}

type systemBlock struct {
	Type         string        `json:"type"`
	Text         string        `json:"text"`
	CacheControl *cacheControl `json:"cache_control,omitempty"`
}

type choice struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

type body struct {
	Model      string        `json:"model"`
	MaxTokens  int           `json:"max_tokens"`
	System     []systemBlock `json:"system,omitempty"`
	Messages   []message     `json:"messages"`
	Tools      []toolSpec    `json:"tools"`
	ToolChoice choice        `json:"tool_choice"`
	Stream     bool          `json:"stream,omitempty"`
}

type reply struct {
	Content []struct {
		Type  string `json:"type"`
		Name  string `json:"name"`
		Input any    `json:"input"`
	} `json:"content"`
	StopReason string `json:"stop_reason"`
	Usage      struct {
		InputTokens              int `json:"input_tokens"`
		OutputTokens             int `json:"output_tokens"`
		CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
		CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	} `json:"usage"`
}

// Call makes one call and says how it ended.
func (c *Client) Call(ctx context.Context, req models.Request) models.Answer {
	request, err := c.request(ctx, req)
	if err != nil {
		return models.Answer{Outcome: models.OutcomeRefused, Reason: err.Error()}
	}
	response, err := c.doer.Do(request)
	if err != nil {
		return failed(ctx, err)
	}
	defer func() { _ = response.Body.Close() }()
	id := response.Header.Get("request-id")
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, mostBody))
		answer := classify(response.StatusCode, response.Header)
		answer.RequestID = id
		return answer
	}
	var answer models.Answer
	if req.OnText != nil {
		answer = decodeStream(ctx, response.Body, req.OnText)
	} else {
		answer = decode(io.LimitReader(response.Body, mostBody))
	}
	answer.RequestID = id
	return answer
}

func (c *Client) request(ctx context.Context, req models.Request) (*http.Request, error) {
	input, err := json.Marshal(req.Input)
	if err != nil {
		return nil, fmt.Errorf("the step input cannot be sent: %w", err)
	}
	content := "The input, as JSON:\n" + string(input)
	if req.Quote != "" {
		content += "\n\nYour last answer did not match the schema: " + req.Quote + "\nAnswer again, matching it."
	}
	data, err := json.Marshal(body{
		Model: req.Model, MaxTokens: req.MaxTokens, System: systemOf(req.Prompt),
		Messages: []message{{Role: "user", Content: content}},
		Tools: []toolSpec{{
			Name: tool, Description: "Give the answer, matching the input schema.", InputSchema: req.Schema,
			CacheControl: ephemeral(),
		}},
		ToolChoice: choice{Type: "tool", Name: tool},
		Stream:     req.OnText != nil,
	})
	if err != nil {
		return nil, fmt.Errorf("the request cannot be built: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the request cannot be built: %w", err)
	}
	request.Header.Set("x-api-key", c.key)
	request.Header.Set("anthropic-version", Version)
	request.Header.Set("content-type", "application/json")
	return request, nil
}

func ephemeral() *cacheControl {
	return &cacheControl{Type: "ephemeral"}
}

// systemOf sends the step's prompt as one cached block, or none when the step has no prompt.
func systemOf(prompt string) []systemBlock {
	if prompt == "" {
		return nil
	}
	return []systemBlock{{Type: "text", Text: prompt, CacheControl: ephemeral()}}
}

func failed(ctx context.Context, err error) models.Answer {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return models.Answer{Outcome: models.OutcomeTimeout, Reason: "the call ran past its time limit"}
	}
	if ctx.Err() != nil {
		return models.Answer{Outcome: models.OutcomeTimeout, Reason: "the call was cut off"}
	}
	return models.Answer{Outcome: models.OutcomeTransient, Reason: "the connection to " + Host + " failed"}
}

// classify reads a status the provider answered, never its body.
func classify(status int, header http.Header) models.Answer {
	reason := fmt.Sprintf("%s answered %d", Host, status)
	switch status {
	case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, 529:
		return models.Answer{Outcome: models.OutcomeTransient, Reason: reason, RetryAfter: retryAfter(header)}
	default:
		if status >= http.StatusInternalServerError {
			return models.Answer{Outcome: models.OutcomeTransient, Reason: reason}
		}
		return models.Answer{Outcome: models.OutcomeRefused, Reason: reason}
	}
}

func retryAfter(header http.Header) time.Duration {
	seconds, err := strconv.ParseFloat(header.Get("retry-after"), 64)
	if err != nil || seconds < 0 {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}

func decode(from io.Reader) models.Answer {
	var answer reply
	if err := json.NewDecoder(from).Decode(&answer); err != nil {
		return models.Answer{Outcome: models.OutcomeTransient, Reason: "the answer from " + Host + " was not JSON"}
	}
	result := models.Answer{
		Outcome: models.OutcomeAnswered, TokensIn: answer.Usage.InputTokens, TokensOut: answer.Usage.OutputTokens,
		CacheWrite: answer.Usage.CacheCreationInputTokens, CacheRead: answer.Usage.CacheReadInputTokens,
	}
	if answer.StopReason == cut {
		result.Outcome = models.OutcomeInvalid
		result.Reason = "the answer was cut off at its most output tokens"
		return result
	}
	for _, part := range answer.Content {
		if part.Type == "tool_use" && part.Name == tool {
			result.Output = part.Input
			return result
		}
	}
	result.Outcome = models.OutcomeInvalid
	result.Reason = "the answer held no " + tool + " tool call"
	return result
}
