// Package local is the guard's adapter for a model served on this machine through the OpenAI-compatible
// /v1/chat/completions. Its address comes from the connection's url setting and must be http or https on a loopback
// host, checked before any call; it sends a key only when the connection names one. Its price is zero, so only the
// token, steps and time limits bind its calls.
package local

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/chat"
)

const path = "/v1/chat/completions"

// Client calls one local address.
type Client struct {
	chat chat.Client
}

// New checks the address and returns a client for it, with the key when the connection names one.
func New(address, key string, doer chat.Doer) (*Client, error) {
	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || !loopback(parsed.Hostname()) ||
		parsed.User != nil {
		return nil, fmt.Errorf("the local model address %q must be http or https on localhost, 127.0.0.1 or ::1, "+
			"with no user or password in it", redacted(address))
	}
	base := parsed.Scheme + "://" + parsed.Host + strings.TrimSuffix(parsed.Path, "/")
	served := &served{url: base + listPath, host: parsed.Host, key: key, doer: unredirected(doer)}
	return &Client{chat: chat.Client{
		URL: base + path, Named: "the local model at " + parsed.Host, Key: key, Doer: doer,
		Words: chat.Words{
			Unopened: "Nothing answers at " + parsed.Host + "; start the server or correct the address",
			Missing:  served.missing,
		},
	}}, nil
}

// redacted is an address with any user and password in it left out, so a refusal never prints them.
func redacted(address string) string {
	scheme, rest, found := strings.Cut(address, "://")
	if !found {
		scheme, rest = "", address
	}
	host := rest
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		host = rest[:end]
	}
	if at := strings.LastIndex(host, "@"); at >= 0 {
		rest = rest[at+1:]
	}
	if !found {
		return rest
	}
	return scheme + "://" + rest
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.Equal(net.IPv4(127, 0, 0, 1)) || ip.Equal(net.IPv6loopback))
}

// Call makes one call. A server that reports no usage counts the most input tokens plus the max output tokens, as an
// estimate, never zero.
func (c *Client) Call(ctx context.Context, req models.Request) models.Answer {
	answer, usage := c.chat.Call(ctx, req)
	if !usage && answer.Outcome == models.OutcomeAnswered || !usage && answer.Outcome == models.OutcomeInvalid {
		answer.TokensIn, answer.TokensOut, answer.Estimate = models.MostTokensIn(req), req.MaxTokens, true
	}
	return answer
}
