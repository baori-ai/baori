// Package compatible is the guard's adapter for any hosted service that speaks the OpenAI Chat Completions format,
// Mistral the first one tested. Its base address comes from the connection's url setting and must be https, carry no
// user or password and name no host on this machine, which stays the local driver's. It reuses the shared chat wire
// code in the Mistral dialect, and every call crosses the doer the guard builds from the connection's fence.
package compatible

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/chat"
)

const (
	chatPath  = "/chat/completions"
	embedPath = "/embeddings"
)

// dialect is how the services this driver was tested against differ from OpenAI's own wire: Mistral reads
// max_tokens and refuses max_completion_tokens, and forces a tool with tool_choice any.
func dialect() chat.Dialect {
	return chat.Dialect{MaxTokens: true, ToolChoiceAny: true}
}

// Client calls one hosted service.
type Client struct {
	chat chat.Client
}

// Base checks a base address and gives it parsed: https, no user or password, a host and none on this machine.
func Base(address string) (*url.URL, error) {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Hostname() == "" ||
		onThisMachine(parsed.Hostname()) {
		return nil, fmt.Errorf("the model service address %q must be https on a host off this machine, with no user "+
			"or password in it; a model on this machine is the local driver's", redacted(address))
	}
	return parsed, nil
}

// New checks the base address and returns a client for its chat completions, with the key as a bearer token.
func New(address, key string, doer chat.Doer) (*Client, error) {
	base, err := Base(address)
	if err != nil {
		return nil, err
	}
	return &Client{chat: chat.Client{
		URL: target(base, chatPath), Named: base.Host, Key: key, Doer: doer, Dialect: dialect(),
	}}, nil
}

func target(base *url.URL, path string) string {
	return base.Scheme + "://" + base.Host + strings.TrimSuffix(base.Path, "/") + path
}

func onThisMachine(host string) bool {
	name := strings.TrimSuffix(strings.ToLower(host), ".")
	if name == "localhost" || strings.HasSuffix(name, ".localhost") {
		return true
	}
	ip := net.ParseIP(name)
	return ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}

func redacted(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return "that cannot be read"
	}
	parsed.User = nil
	return parsed.String()
}

// Call makes one call. A service that reports no usage counts the most input tokens plus the max output tokens,
// marked as an estimate, so its cost is shown as unknown and never as zero.
func (c *Client) Call(ctx context.Context, req models.Request) models.Answer {
	answer, usage := c.chat.Call(ctx, req)
	if !usage && (answer.Outcome == models.OutcomeAnswered || answer.Outcome == models.OutcomeInvalid) {
		answer.TokensIn, answer.TokensOut, answer.Estimate = models.MostTokensIn(req), req.MaxTokens, true
	}
	return answer
}
