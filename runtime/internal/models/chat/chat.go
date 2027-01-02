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
	"net"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/ratelimit"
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
	URL     string
	Named   string
	Key     string
	Doer    Doer
	Dialect Dialect
	Words   Words
}

// Words are an adapter's own sentences for two failures. Its zero value keeps the sentences every adapter shares.
type Words struct {
	// Unopened is said when no connection can be opened to the address.
	Unopened string
	// Missing is asked once after a 404, for the model the call named; an empty sentence keeps the shared one.
	Missing func(ctx context.Context, model string) string
}

// Dialect is how a service that speaks the OpenAI format differs from OpenAI's own wire. Its zero value is OpenAI's.
type Dialect struct {
	// MaxTokens sends the most output tokens as max_tokens instead of max_completion_tokens.
	MaxTokens bool
	// ToolChoiceAny forces the one answer function with tool_choice any instead of naming it.
	ToolChoiceAny bool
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
	MaxOutput  int        `json:"max_completion_tokens,omitempty"`
	MaxTokens  int        `json:"max_tokens,omitempty"`
	Messages   []message  `json:"messages"`
	Tools      []toolSpec `json:"tools"`
	ToolChoice any        `json:"tool_choice"`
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
		answer := c.refusedBy(ctx, response, req.Model)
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
	content, err := req.Message()
	if err != nil {
		return nil, err
	}
	messages := []message{{Role: "user", Content: content}}
	if req.Prompt != "" {
		messages = append([]message{{Role: "system", Content: req.Prompt}}, messages...)
	}
	data, err := json.Marshal(c.Dialect.shape(body{
		Model: req.Model, Messages: messages,
		Tools: []toolSpec{{Type: "function", Function: function{
			Name: tool, Description: "Give the answer, matching the parameters schema.", Parameters: req.Schema,
		}}},
		Stream:  req.OnText != nil,
		Options: streamOptions(req),
	}, req.MaxTokens))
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

// shape sets the most output tokens and the forced function in the dialect's own keys.
func (d Dialect) shape(sent body, most int) body {
	sent.MaxOutput, sent.ToolChoice = most, toolSpec{Type: "function", Function: function{Name: tool}}
	if d.MaxTokens {
		sent.MaxOutput, sent.MaxTokens = 0, most
	}
	if d.ToolChoiceAny {
		sent.ToolChoice = "any"
	}
	return sent
}

func (c *Client) failed(ctx context.Context, err error) models.Answer {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return models.Answer{Outcome: models.OutcomeTimeout, Reason: "the call ran past its time limit"}
	}
	if ctx.Err() != nil {
		return models.Answer{Outcome: models.OutcomeTimeout, Reason: "the call was cut off"}
	}
	reason := "the connection to " + c.Named + " failed"
	if opening := new(*net.OpError); c.Words.Unopened != "" && errors.As(err, opening) && (*opening).Op == "dial" {
		reason = c.Words.Unopened
	}
	return models.Answer{Outcome: models.OutcomeTransient, Reason: reason}
}

// refusedBy reads how a call ended that was answered with anything but 200, never the answer's body. After a 404 the
// adapter may say what the server does have; that sentence changes nothing else of the answer.
func (c *Client) refusedBy(ctx context.Context, response *http.Response, model string) models.Answer {
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, mostBody))
	ratelimit.Answered(ctx, response.StatusCode)
	answer := c.classify(response.StatusCode, response.Header)
	if response.StatusCode != http.StatusNotFound || c.Words.Missing == nil {
		return answer
	}
	if said := c.Words.Missing(ctx, model); said != "" {
		answer.Reason = said
	}
	return answer
}

// classify reads a status the server answered, never its body.
func (c *Client) classify(status int, header http.Header) models.Answer {
	reason := fmt.Sprintf("%s answered %d", c.Named, status)
	if status == http.StatusTooManyRequests || status >= http.StatusInternalServerError {
		return models.Answer{Outcome: models.OutcomeTransient, Reason: reason, RetryAfter: models.RetryAfter(header)}
	}
	return models.Answer{Outcome: models.OutcomeRefused, Reason: reason}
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
