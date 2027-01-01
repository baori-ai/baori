package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/ratelimit"
)

// responses is the Responses API, whose background mode answers a callback step.
const responses = "https://" + Host + "/v1/responses"

// mostBody is the most of a response body a background call reads.
const mostBody = 1 << 20

// The statuses of a background response that are not finished.
const (
	statusQueued     = "queued"
	statusInProgress = "in_progress"
	statusCompleted  = "completed"
	statusIncomplete = "incomplete"
)

type format struct {
	Type   string          `json:"type"`
	Name   string          `json:"name"`
	Schema json.RawMessage `json:"schema"`
}

type started struct {
	Model        string            `json:"model"`
	Instructions string            `json:"instructions,omitempty"`
	Input        string            `json:"input"`
	MaxOutput    int               `json:"max_output_tokens,omitempty"`
	Background   bool              `json:"background"`
	Metadata     map[string]string `json:"metadata,omitempty"`
	Text         struct {
		Format format `json:"format"`
	} `json:"text"`
}

type response struct {
	ID       string            `json:"id"`
	Status   string            `json:"status"`
	Metadata map[string]string `json:"metadata"`
	Output   []struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"output"`
	Usage *struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
		Details      struct {
			Cached int `json:"cached_tokens"`
		} `json:"input_tokens_details"`
	} `json:"usage"`
}

// Start starts a call in background mode and gives the response id; the answer is pending once it started.
func (c *Client) Start(ctx context.Context, req models.Request, metadata map[string]string) (string, models.Answer) {
	content, err := req.Message()
	if err != nil {
		return "", models.Answer{Outcome: models.OutcomeRefused, Reason: err.Error()}
	}
	body := started{
		Model: req.Model, Instructions: req.Prompt, Input: content, MaxOutput: req.MaxTokens, Background: true,
		Metadata: metadata,
	}
	body.Text.Format = format{Type: "json_schema", Name: "answer", Schema: schemaOf(req.Schema)}
	data, err := json.Marshal(body)
	if err != nil {
		return "", models.Answer{Outcome: models.OutcomeRefused, Reason: "the request cannot be built"}
	}
	got, answer := c.send(ctx, http.MethodPost, responses, data)
	if got == nil {
		return "", answer
	}
	return got.ID, models.Answer{Outcome: models.OutcomePending, RequestID: answer.RequestID}
}

func schemaOf(schema json.RawMessage) json.RawMessage {
	if len(schema) == 0 {
		return json.RawMessage(`{"type":"object"}`)
	}
	return schema
}

// Fetch reads a background response by its id: pending until it finished, then answered with its output and usage,
// or how it failed.
func (c *Client) Fetch(ctx context.Context, id string) (models.Answer, map[string]string) {
	got, answer := c.send(ctx, http.MethodGet, responses+"/"+id, nil)
	if got == nil {
		return answer, nil
	}
	return finished(*got), got.Metadata
}

// Cancel cancels a background response by its id; cancelling one already ended changes nothing.
func (c *Client) Cancel(ctx context.Context, id string) error {
	if got, answer := c.send(ctx, http.MethodPost, responses+"/"+id+"/cancel", nil); got == nil {
		return fmt.Errorf("cancelling a background response: %s", answer.Reason)
	}
	return nil
}

func finished(got response) models.Answer {
	result := models.Answer{Outcome: models.OutcomePending}
	if got.Usage != nil {
		result.TokensIn = got.Usage.InputTokens - got.Usage.Details.Cached
		result.CacheRead, result.TokensOut = got.Usage.Details.Cached, got.Usage.OutputTokens
	}
	switch got.Status {
	case statusQueued, statusInProgress:
		return result
	case statusCompleted:
		return answered(result, got)
	case statusIncomplete:
		result.Outcome, result.Reason = models.OutcomeInvalid, "the answer was cut off at its most output tokens"
	default:
		result.Outcome, result.Reason = models.OutcomeRefused, "the background call ended "+got.Status
	}
	return result
}

func answered(result models.Answer, got response) models.Answer {
	for _, item := range got.Output {
		for _, part := range item.Content {
			var output any
			if part.Type == "output_text" && json.Unmarshal([]byte(part.Text), &output) == nil {
				result.Outcome, result.Output = models.OutcomeAnswered, output
				return result
			}
		}
	}
	result.Outcome, result.Reason = models.OutcomeInvalid, "the answer held no JSON text"
	return result
}

// send makes one request of the Responses API and reads its body, or says how it failed with no provider body.
func (c *Client) send(ctx context.Context, method, url string, data []byte) (*response, models.Answer) {
	request, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(data))
	if err != nil {
		return nil, models.Answer{Outcome: models.OutcomeRefused, Reason: "the request cannot be built"}
	}
	request.Header.Set("authorization", "Bearer "+c.chat.Key)
	request.Header.Set("content-type", "application/json")
	reply, err := c.chat.Doer.Do(request)
	if err != nil {
		return nil, models.Answer{Outcome: models.OutcomeTransient, Reason: "the connection to " + Host + " failed"}
	}
	defer func() { _ = reply.Body.Close() }()
	ratelimit.Answered(ctx, reply.StatusCode)
	id := reply.Header.Get("x-request-id")
	if reply.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(reply.Body, mostBody))
		reason := fmt.Sprintf("%s answered %d", Host, reply.StatusCode)
		outcome := models.OutcomeRefused
		if reply.StatusCode == http.StatusTooManyRequests || reply.StatusCode >= http.StatusInternalServerError {
			outcome = models.OutcomeTransient
		}
		return nil, models.Answer{Outcome: outcome, Reason: reason, RequestID: id}
	}
	var got response
	if json.NewDecoder(io.LimitReader(reply.Body, mostBody)).Decode(&got) != nil || got.ID == "" {
		return nil, models.Answer{Outcome: models.OutcomeTransient, Reason: "the answer from " + Host + " was not JSON"}
	}
	return &got, models.Answer{RequestID: id}
}
