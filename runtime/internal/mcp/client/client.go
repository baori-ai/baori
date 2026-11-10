// Package client is the guard's outbound MCP client: JSON-RPC 2.0 over the Streamable HTTP transport at the protocol
// version the inbound adapter speaks. It initializes a session, lists tools page by page and calls one tool, reading
// an answer as plain JSON or as a server-sent event stream. It uses a server's tools only: a request the server sends
// back is refused, and resources and prompts are never read. A redirect is never followed, an answer is capped, and no
// error carries the token or a server body. Standard library only.
package client

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// The ways a session can fail. Each is a sentence with no token and no server body in it.
var (
	ErrUnreachable = errors.New("the server could not be reached")
	ErrRefused     = errors.New("the server refused the key or token")
	ErrProtocol    = errors.New("the server gave an answer that is not MCP")
	ErrVersion     = errors.New("the server speaks another MCP version")
	ErrTimeout     = errors.New("the server gave no answer in time")
	ErrTooLarge    = errors.New("the server's answer is over the size limit")
	ErrRedirect    = errors.New("the server answered with a redirect, which is never followed")
	ErrDrift       = errors.New("the server no longer takes this call as pinned")
	ErrNotSent     = errors.New("the call was not sent")
)

// Limit is the longest a tool list fetch or one tool call may take. An answer at the limit is taken.
const Limit = 30 * time.Second

// MaxBody is the most bytes one answer may hold. An answer of exactly this size is taken.
const MaxBody = 1 << 20

// maxPages is the most pages of a tool list the client follows before it gives up.
const maxPages = 100

// grace lets an answer that lands exactly at the limit through before the deadline fires.
const grace = time.Nanosecond

// Options says where a server is and how to reach it. Transport is the connection's own egress, so a request leaves
// only for a host the connection may reach.
type Options struct {
	Connection string
	URL        string
	Token      string
	Headers    map[string]string
	Transport  http.RoundTripper
	Limit      time.Duration
	Logger     *slog.Logger
}

// Client reaches one MCP server for one connection.
type Client struct {
	options Options
	http    *http.Client
}

func keepResponse(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

// New builds a client. A missing limit is the 30 second limit, and a missing logger discards.
func New(options Options) *Client {
	if options.Limit == 0 {
		options.Limit = Limit
	}
	if options.Logger == nil {
		options.Logger = slog.New(slog.DiscardHandler)
	}
	if options.Transport == nil {
		options.Transport = http.DefaultTransport
	}
	return &Client{
		options: options,
		http:    &http.Client{Transport: options.Transport, CheckRedirect: keepResponse},
	}
}

func (c *Client) bounded(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, c.options.Limit+grace)
}

func (c *Client) named(ctx context.Context, err error) error {
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("connection %s: %w", c.options.Connection, err)
	}
	late := fmt.Errorf("connection %s: %w: the limit is %s", c.options.Connection, ErrTimeout, c.options.Limit)
	if errors.Is(err, ErrNotSent) {
		return fmt.Errorf("%w: %w", ErrNotSent, late)
	}
	return late
}
