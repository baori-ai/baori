package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"unicode/utf8"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/ratelimit"
)

type embedBody struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type embedReply struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float64 `json:"embedding"`
	} `json:"data"`
	Usage *struct {
		PromptTokens int `json:"prompt_tokens"`
	} `json:"usage"`
}

// Embedder calls one OpenAI-compatible embeddings address, with a key sent as a bearer token only when it has one.
type Embedder struct {
	URL   string
	Named string
	Key   string
	Doer  Doer
}

// Embed makes one embedding call and says how it ended. A server that reports no usage is counted at its most: a
// token for each byte of the texts.
func (e *Embedder) Embed(ctx context.Context, req models.EmbedRequest) models.Embedded {
	call := Client{URL: e.URL, Named: e.Named, Key: e.Key, Doer: e.Doer}
	request, err := e.request(ctx, req)
	if err != nil {
		return models.Embedded{Outcome: models.OutcomeRefused, Reason: err.Error()}
	}
	response, err := e.Doer.Do(request)
	if err != nil {
		failed := call.failed(ctx, err)
		return models.Embedded{Outcome: failed.Outcome, Reason: failed.Reason}
	}
	defer func() { _ = response.Body.Close() }()
	id := response.Header.Get("x-request-id")
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, mostBody))
		ratelimit.Answered(ctx, response.StatusCode)
		classified := call.classify(response.StatusCode, response.Header)
		return models.Embedded{
			Outcome: classified.Outcome, Reason: classified.Reason, RetryAfter: classified.RetryAfter, RequestID: id,
		}
	}
	embedded := e.decode(io.LimitReader(response.Body, mostBody), req)
	embedded.RequestID = id
	return embedded
}

func (e *Embedder) request(ctx context.Context, req models.EmbedRequest) (*http.Request, error) {
	data, err := json.Marshal(embedBody{Model: req.Model, Input: req.Texts})
	if err != nil {
		return nil, fmt.Errorf("the request cannot be built: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, e.URL, bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the request cannot be built: %w", err)
	}
	if e.Key != "" {
		request.Header.Set("authorization", "Bearer "+e.Key)
	}
	request.Header.Set("content-type", "application/json")
	return request, nil
}

func (e *Embedder) decode(from io.Reader, req models.EmbedRequest) models.Embedded {
	var answer embedReply
	if err := json.NewDecoder(from).Decode(&answer); err != nil {
		return models.Embedded{Outcome: models.OutcomeTransient, Reason: "the answer from " + e.Named + " was not JSON"}
	}
	vectors := make([][]float64, len(req.Texts))
	for _, each := range answer.Data {
		if each.Index < 0 || each.Index >= len(vectors) || len(each.Embedding) == 0 {
			return models.Embedded{Outcome: models.OutcomeInvalid, Reason: "the answer held a vector for no text asked"}
		}
		vectors[each.Index] = each.Embedding
	}
	for _, vector := range vectors {
		if vector == nil {
			return models.Embedded{Outcome: models.OutcomeInvalid, Reason: "the answer left a text without a vector"}
		}
	}
	result := models.Embedded{Outcome: models.OutcomeAnswered, Vectors: vectors}
	if answer.Usage != nil {
		result.TokensIn = answer.Usage.PromptTokens
		return result
	}
	for _, text := range req.Texts {
		result.TokensIn += max(utf8.RuneCountInString(text), len(text))
	}
	result.Estimate = true
	return result
}
