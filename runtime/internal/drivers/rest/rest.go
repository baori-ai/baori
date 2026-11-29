// Package rest is the one way the Azure, Google Cloud and DigitalOcean drivers send a REST call, so retry, paging,
// long-running-operation polling and the bearer token live once rather than in three cloud packages. The base address
// comes from the driver's endpoint seam, a test run refuses any host that is not local, only 429 and 5xx answers are
// retried, after the provider's Retry-After or a capped, jittered backoff and under one overall deadline, an answer
// over the size cap is refused, and no token, request body or answer body ever reaches an error or a log line.
package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// The defaults of a client: the overall deadline of one call with its retries, and the largest answer read.
const (
	DefaultDeadline    = 2 * time.Minute
	DefaultAnswerLimit = 4 << 20
	requestTimeout     = 30 * time.Second
)

// ErrForeignHost refuses an absolute address, such as a next-page link or an operation address, that is not on the
// client's own host, so the bearer token is never sent anywhere else.
var ErrForeignHost = errors.New("the address is not on the provider's host")

// Client sends REST calls to one provider host.
type Client struct {
	// Provider names the cloud in errors and log lines, such as Azure, Google Cloud or DigitalOcean.
	Provider string
	// Base is the scheme and host the calls reach, with an optional path prefix, as the driver's endpoint seam gives.
	Base string
	// EndpointKey is the environment key of the driver's endpoint seam, named when a test run's host is refused.
	EndpointKey string
	// Tokens gives the bearer token sent with every call; nil sends none, as a token endpoint is called.
	Tokens *Tokens
	// HTTP sends the requests; nil is a client with a thirty second timeout.
	HTTP *http.Client
	// Clock waits between attempts and polls and keeps the deadline; nil is the system clock.
	Clock scheduler.Clock
	// Retry is the backoff; the zero value is the default.
	Retry Retry
	// Deadline bounds one call with all its retries; zero is DefaultDeadline.
	Deadline time.Duration
	// AnswerLimit is the largest answer body read; zero is DefaultAnswerLimit.
	AnswerLimit int64
	// Logger takes one line for each retry with the provider, the action, the status and the wait; nil logs nothing.
	Logger *slog.Logger
}

// Request is one call. Path is relative to Base, or an absolute address on Base's host. JSON, when Body is empty, is
// written as the body. IfMatch, when set, is sent as If-Match, so a deploy or rollback changes only the version read.
type Request struct {
	Method  string
	Path    string
	Query   url.Values
	Header  http.Header
	Body    []byte
	JSON    any
	IfMatch string
}

// Answer is a successful answer.
type Answer struct {
	Status int
	Header http.Header
	Body   []byte
}

// ETag is the answer's entity tag, sent back as Request.IfMatch.
func (a Answer) ETag() string {
	return a.Header.Get("ETag")
}

// Decode reads the answer's JSON body into out; an empty body leaves out as it was.
func (a Answer) Decode(out any) error {
	if len(bytes.TrimSpace(a.Body)) == 0 {
		return nil
	}
	if err := json.Unmarshal(a.Body, out); err != nil {
		return fmt.Errorf("the answer is not the JSON expected: %w", err)
	}
	return nil
}

// Call sends the request and reads the answer's JSON body into out when out is not nil.
func (c *Client) Call(ctx context.Context, request Request, out any) (Answer, error) {
	answer, err := c.Do(ctx, request)
	if err != nil || out == nil {
		return answer, err
	}
	return answer, answer.Decode(out)
}

// Do sends the request, retrying only 429 and 5xx answers under the deadline, and gives a refusal as an *Error. A 401
// with a token drops it and sends once more with a fresh one.
func (c *Client) Do(ctx context.Context, request Request) (Answer, error) {
	if err := c.guard(); err != nil {
		return Answer{}, err
	}
	deadline := c.deadline()
	bounded, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()
	ends := c.clock().Now().Add(deadline)
	retry := c.Retry.filled()
	refreshed := false
	for attempt := 1; ; attempt++ {
		answer, err := c.once(bounded, request)
		if err == nil {
			return answer, nil
		}
		if !refreshed && c.stale(err) {
			refreshed = true
			attempt--
			continue
		}
		wait, again := backoff(err, attempt, retry)
		if !again || c.clock().Now().Add(wait).After(ends) {
			return Answer{}, err
		}
		c.logRetry(bounded, err, attempt, wait)
		if c.clock().Sleep(bounded, wait) != nil {
			return Answer{}, err
		}
	}
}

func (c *Client) deadline() time.Duration {
	if c.Deadline <= 0 {
		return DefaultDeadline
	}
	return c.Deadline
}

func (c *Client) clock() scheduler.Clock {
	if c.Clock == nil {
		return scheduler.SystemClock{}
	}
	return c.Clock
}

func (c *Client) stale(err error) bool {
	if c.Tokens == nil || !IsStatus(err, http.StatusUnauthorized) {
		return false
	}
	c.Tokens.Drop()
	return true
}

func (c *Client) logRetry(ctx context.Context, err error, attempt int, wait time.Duration) {
	var refused *Error
	if c.Logger == nil || !errors.As(err, &refused) {
		return
	}
	c.Logger.LogAttrs(ctx, slog.LevelWarn, "provider call retried", slog.String("provider", c.Provider),
		slog.String("action", refused.Action), slog.Int("status", refused.Status), slog.Int("attempt", attempt),
		slog.Duration("wait", wait))
}

func (c *Client) once(ctx context.Context, request Request) (Answer, error) {
	built, action, err := c.build(ctx, request)
	if err != nil {
		return Answer{}, err
	}
	answer, err := drivercommon.HTTPClient(c.HTTP, requestTimeout).Do(built)
	if err != nil {
		return Answer{}, &Error{Provider: c.Provider, Action: action, Network: true}
	}
	defer func() { _ = answer.Body.Close() }()
	limit := c.limit()
	body, err := io.ReadAll(io.LimitReader(answer.Body, limit+1))
	if err != nil {
		return Answer{}, &Error{Provider: c.Provider, Action: action, Network: true}
	}
	if int64(len(body)) > limit {
		return Answer{}, &Error{Provider: c.Provider, Action: action, Status: answer.StatusCode, TooLarge: limit}
	}
	if answer.StatusCode < http.StatusOK || answer.StatusCode >= http.StatusMultipleChoices {
		return Answer{}, &Error{
			Provider: c.Provider, Action: action, Status: answer.StatusCode, Code: codeOf(body),
			after: retryAfter(answer.Header, c.clock().Now()),
		}
	}
	return Answer{Status: answer.StatusCode, Header: answer.Header, Body: body}, nil
}

func (c *Client) limit() int64 {
	if c.AnswerLimit <= 0 {
		return DefaultAnswerLimit
	}
	return c.AnswerLimit
}

func (c *Client) build(ctx context.Context, request Request) (*http.Request, string, error) {
	target, err := c.resolve(request)
	if err != nil {
		return nil, "", err
	}
	action := request.Method + " " + target.Path
	body, header, err := bodyOf(request)
	if err != nil {
		return nil, action, fmt.Errorf("writing the %s call %s: %w", c.Provider, action, err)
	}
	built, err := http.NewRequestWithContext(ctx, request.Method, target.String(), bytes.NewReader(body))
	if err != nil {
		return nil, action, fmt.Errorf("making the %s call %s: %w", c.Provider, action, err)
	}
	built.Header = header
	if request.IfMatch != "" {
		built.Header.Set("If-Match", request.IfMatch)
	}
	if c.Tokens != nil {
		token, err := c.Tokens.Value(ctx)
		if err != nil {
			return nil, action, fmt.Errorf("the %s call %s has no token: %w", c.Provider, action, err)
		}
		built.Header.Set("Authorization", "Bearer "+token)
	}
	return built, action, nil
}

func bodyOf(request Request) ([]byte, http.Header, error) {
	header := request.Header.Clone()
	if header == nil {
		header = http.Header{}
	}
	header.Set("Accept", "application/json")
	if len(request.Body) > 0 || request.JSON == nil {
		return request.Body, header, nil
	}
	written, err := json.Marshal(request.JSON)
	if err != nil {
		return nil, header, err
	}
	header.Set("Content-Type", "application/json")
	return written, header, nil
}

// resolve gives the address a request reaches: its path under Base, or its absolute address when that is on Base's
// scheme and host.
func (c *Client) resolve(request Request) (*url.URL, error) {
	base, err := url.Parse(c.Base)
	if err != nil || base.Host == "" {
		return nil, fmt.Errorf("the %s address %q cannot be read as scheme and host", c.Provider, c.Base)
	}
	if strings.HasPrefix(request.Path, "https://") || strings.HasPrefix(request.Path, "http://") {
		target, err := url.Parse(request.Path)
		if err != nil || target.Scheme != base.Scheme || target.Host != base.Host {
			return nil, fmt.Errorf("%w: a %s address on %s was given, which is not %s", ErrForeignHost, c.Provider,
				hostOf(target), base.Host)
		}
		return target, nil
	}
	target := *base
	target.Path = strings.TrimSuffix(base.Path, "/") + request.Path
	target.RawQuery = request.Query.Encode()
	return &target, nil
}

func hostOf(target *url.URL) string {
	if target == nil {
		return "an unreadable host"
	}
	return target.Host
}
