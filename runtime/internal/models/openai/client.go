// Package openai is the guard's adapter for the OpenAI Chat Completions API. It holds the key in memory only, calls the
// one host it fixes, and asks for the answer as a forced function call whose parameters are the step's output schema.
package openai

import (
	"context"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/chat"
)

// The host this adapter is pinned to. Nothing in config or a step can change it.
const (
	Host = "api.openai.com"
	url  = "https://" + Host + "/v1/chat/completions"
)

// Client calls Chat Completions with one key.
type Client struct {
	chat chat.Client
}

// New returns a client for a key, sending through the doer.
func New(key string, doer chat.Doer) *Client {
	return &Client{chat: chat.Client{URL: url, Named: Host, Key: key, Doer: doer}}
}

// Call makes one call and says how it ended.
func (c *Client) Call(ctx context.Context, req models.Request) models.Answer {
	answer, _ := c.chat.Call(ctx, req)
	return answer
}
