package client

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/mcp"
)

func mcpVersion() string {
	return mcp.ProtocolVersion
}

type block struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Result is the answer of one tool call: the structured content when the server gives it, the content blocks, and
// whether the server marked the answer as an error.
type Result struct {
	Structured json.RawMessage `json:"structuredContent,omitempty"`
	Content    json.RawMessage `json:"content,omitempty"`
	IsError    bool            `json:"isError,omitempty"`
}

// Text joins the text blocks of the content. It is the server's own text and stays untrusted.
func (r Result) Text() string {
	var blocks []block
	if err := json.Unmarshal(r.Content, &blocks); err != nil {
		return ""
	}
	texts := make([]string, 0, len(blocks))
	for _, one := range blocks {
		if one.Type == "text" {
			texts = append(texts, one.Text)
		}
	}
	return strings.Join(texts, "\n")
}

// Call runs one tool by the server's own name with the given arguments, once. An error that wraps ErrNotSent came
// before the call left; any other error leaves it unknown whether the server acted.
func (c *Client) Call(ctx context.Context, name string, arguments json.RawMessage) (Result, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	s, err := c.open(ctx)
	if err != nil {
		return Result{}, c.named(ctx, fmt.Errorf("%w: %w", ErrNotSent, err))
	}
	if arguments == nil {
		arguments = json.RawMessage("{}")
	}
	raw, err := s.request(ctx, methodCall, map[string]any{"name": name, "arguments": arguments})
	if err != nil {
		return Result{}, c.named(ctx, err)
	}
	var result Result
	if err := json.Unmarshal(raw, &result); err != nil {
		return Result{}, c.named(ctx, fmt.Errorf("%w: its tool answer cannot be read", ErrProtocol))
	}
	return result, nil
}
