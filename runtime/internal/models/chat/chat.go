// Package chat is the call both the OpenAI and the local adapter make: Chat Completions with a forced function call
// whose parameters are the step's output schema. It names no host; each adapter gives it the one address it calls,
// and it classifies every way a call can end without carrying the provider's body or a key into any sentence.
package chat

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

const (
	tool = "answer"
	cut  = "length"
	// mostBody is the most of a success body a call reads.
	mostBody = 1 << 20
)

// Doer sends one request. *http.Client satisfies it; the tests give a stub, so no test reaches the network.
type Doer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Client calls one Chat Completions address, with a key sent as a bearer token only when it has one.
type Client struct {
	URL   string
	Named string
	Key   string
	Doer  Doer
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type function struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

type toolSpec struct {
	Type     string   `json:"type"`
	Function function `json:"function"`
}

type body struct {
	Model      string     `json:"model"`
	MaxTokens  int        `json:"max_completion_tokens"`
	Messages   []message  `json:"messages"`
	Tools      []toolSpec `json:"tools"`
	ToolChoice toolSpec   `json:"tool_choice"`
	Stream     bool       `json:"stream,omitempty"`
	Options    *options   `json:"stream_options,omitempty"`
}

// options asks a stream to end with one frame of token counts.
type options struct {
	IncludeUsage bool `json:"include_usage"`
}

type reply struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			ToolCalls []struct {
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

// Call makes one call and says how it ended. Usage says whether the server reported its token counts.
func (c *Client) Call(ctx context.Context, req models.Request) (models.Answer, bool) {
	request, err := c.request(ctx, req)
	if err != nil {
		return models.Answer{Outcome: models.OutcomeRefused, Reason: err.Error()}, false
	}
	response, err := c.Doer.Do(request)
	if err != nil {
		return c.failed(ctx, err), false
	}
	defer func() { _ = response.Body.Close() }()
	id := response.Header.Get("x-request-id")
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, mostBody))
		answer := c.classify(response.StatusCode, response.Header)
		answer.RequestID = id
		return answer, false
	}
	if req.OnText != nil {
		answer, usage := c.decodeStream(ctx, response.Body, req.OnText)
		answer.RequestID = id
		return answer, usage
	}
	answer, usage := c.decode(io.LimitReader(response.Body, mostBody))
	answer.RequestID = id
	return answer, usage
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
	messages := []message{{Role: "user", Content: content}}
	if req.Prompt != "" {
		messages = append([]message{{Role: "system", Content: req.Prompt}}, messages...)
	}
	data, err := json.Marshal(body{
		Model: req.Model, MaxTokens: req.MaxTokens, Messages: messages,
		Tools: []toolSpec{{Type: "function", Function: function{
			Name: tool, Description: "Give the answer, matching the parameters schema.", Parameters: req.Schema,
		}}},
		ToolChoice: toolSpec{Type: "function", Function: function{Name: tool}},
		Stream:     req.OnText != nil,
		Options:    streamOptions(req),
	})
	if err != nil {
		return nil, fmt.Errorf("the request cannot be built: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the request cannot be built: %w", err)
	}
	if c.Key != "" {
		request.Header.Set("authorization", "Bearer "+c.Key)
	}
	request.Header.Set("content-type", "application/json")
	return request, nil
}

func (c *Client) failed(ctx context.Context, err error) models.Answer {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return models.Answer{Outcome: models.OutcomeTimeout, Reason: "the call ran past its time limit"}
	}
	if ctx.Err() != nil {
		return models.Answer{Outcome: models.OutcomeTimeout, Reason: "the call was cut off"}
	}
	return models.Answer{Outcome: models.OutcomeTransient, Reason: "the connection to " + c.Named + " failed"}
}

// classify reads a status the server answered, never its body.
func (c *Client) classify(status int, header http.Header) models.Answer {
	reason := fmt.Sprintf("%s answered %d", c.Named, status)
	if status == http.StatusTooManyRequests || status >= http.StatusInternalServerError {
		return models.Answer{Outcome: models.OutcomeTransient, Reason: reason, RetryAfter: retryAfter(header)}
	}
	return models.Answer{Outcome: models.OutcomeRefused, Reason: reason}
}

func retryAfter(header http.Header) time.Duration {
	seconds, err := strconv.ParseFloat(header.Get("retry-after"), 64)
	if err != nil || seconds < 0 {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}

func (c *Client) decode(from io.Reader) (models.Answer, bool) {
	var answer reply
	if err := json.NewDecoder(from).Decode(&answer); err != nil {
		return models.Answer{Outcome: models.OutcomeTransient, Reason: "the answer from " + c.Named + " was not JSON"}, false
	}
	result := models.Answer{Outcome: models.OutcomeInvalid}
	if answer.Usage != nil {
		result.TokensIn, result.TokensOut = answer.Usage.PromptTokens, answer.Usage.CompletionTokens
	}
	if len(answer.Choices) == 0 {
		result.Reason = "the answer held no choice"
		return result, answer.Usage != nil
	}
	choice := answer.Choices[0]
	if choice.FinishReason == cut {
		result.Reason = "the answer was cut off at its most output tokens"
		return result, answer.Usage != nil
	}
	for _, call := range choice.Message.ToolCalls {
		var output any
		if call.Function.Name == tool && json.Unmarshal([]byte(call.Function.Arguments), &output) == nil {
			result.Outcome, result.Output = models.OutcomeAnswered, output
			return result, answer.Usage != nil
		}
	}
	result.Reason = "the answer held no " + tool + " function call"
	return result, answer.Usage != nil
}
