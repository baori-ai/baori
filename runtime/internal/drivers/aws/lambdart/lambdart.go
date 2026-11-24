// Package lambdart is the Lambda Runtime API loop of the runtime image. It reads each invocation from the Runtime API
// and answers it. A request to the function address (a function URL event signed with IAM) is sent to the guard on the
// loopback, and the guard's answer is streamed back with the Runtime API's streaming response protocol, so one long
// answer can last until Lambda's 15 minute ceiling. Every other invocation (the front door, the WebSocket API, the
// scheduler, a wake) gets the image's fixed answer, as before. It uses the standard library alone.
package lambdart

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Key is the environment key Lambda sets to the Runtime API's address; it is unset outside Lambda.
const Key = "AWS_LAMBDA_RUNTIME_API"

// The Runtime API paths and headers, as AWS documents them for a custom runtime.
const (
	invocation      = "/2018-06-01/runtime/invocation/"
	headerRequestID = "Lambda-Runtime-Aws-Request-Id"
	headerDeadline  = "Lambda-Runtime-Deadline-Ms"
	headerMode      = "Lambda-Runtime-Function-Response-Mode"
	headerErrorType = "Lambda-Runtime-Function-Error-Type"
	headerErrorBody = "Lambda-Runtime-Function-Error-Body"
	// IntegrationType is the content type of a streamed function URL answer: a JSON prelude, eight NUL bytes, then the
	// body.
	IntegrationType = "application/vnd.awslambda.http-integration-response"
	streaming       = "streaming"
	jsonType        = "application/json"
)

// The defaults of a Loop: how long before the deadline the stream ends cleanly, and the most it streams. AWS documents
// a size limit for a streamed response; MaxStream stays well under it, and A8 measures what a real stream reaches.
const (
	DefaultMargin    = 2 * time.Second
	DefaultMaxStream = 20 << 20
)

// Under gives the Runtime API's address and whether the process runs under Lambda.
func Under(getenv func(string) string) (string, bool) {
	api := getenv(Key)
	return api, api != ""
}

// Loop answers invocations from the Runtime API at API (host:port). Guard is the guard's loopback base URL, Fallback
// the fixed answer every invocation that is not a function address request gets. Client, Now, Margin and MaxStream
// default to a client with no timeout, the system clock, DefaultMargin and DefaultMaxStream.
type Loop struct {
	API       string
	Guard     string
	Fallback  []byte
	Client    *http.Client
	Now       func() time.Time
	Margin    time.Duration
	MaxStream int64
}

// Run answers invocations until the context ends. A Runtime API that cannot be reached is tried again after a pause.
func (l Loop) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		if err := l.Once(ctx); err != nil && ctx.Err() == nil {
			select {
			case <-ctx.Done():
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	return ctx.Err()
}

// Once reads the next invocation and answers it.
func (l Loop) Once(ctx context.Context) error {
	next, err := l.next(ctx)
	if err != nil {
		return err
	}
	if !next.event.functionAddress() {
		return l.post(ctx, next.id, "/response", jsonType, l.Fallback, nil)
	}
	return l.stream(ctx, next)
}

// invoked is one invocation as the Runtime API handed it over. An event that is not JSON reads as an empty event, which
// is not a function address request and gets the fixed answer.
type invoked struct {
	id       string
	deadline time.Time
	event    event
}

func (l Loop) next(ctx context.Context) (invoked, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.url("next"), nil)
	if err != nil {
		return invoked{}, fmt.Errorf("asking for the next invocation: %w", err)
	}
	resp, err := l.client().Do(req)
	if err != nil {
		return invoked{}, fmt.Errorf("asking for the next invocation: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return invoked{}, fmt.Errorf("reading the next invocation: %w", err)
	}
	next := invoked{id: resp.Header.Get(headerRequestID)}
	if next.id == "" {
		return invoked{}, errors.New("the Runtime API gave an invocation with no request id")
	}
	if ms, err := strconv.ParseInt(resp.Header.Get(headerDeadline), 10, 64); err == nil {
		next.deadline = time.UnixMilli(ms)
	}
	_ = json.Unmarshal(body, &next.event)
	return next, nil
}

// post sends one buffered answer or error for the request id.
func (l Loop) post(ctx context.Context, id, kind, contentType string, body []byte, header http.Header) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.url(id+kind), strings.NewReader(string(body)))
	if err != nil {
		return fmt.Errorf("answering invocation %s: %w", id, err)
	}
	req.Header.Set("Content-Type", contentType)
	for name, values := range header {
		req.Header[name] = values
	}
	resp, err := l.client().Do(req)
	if err != nil {
		return fmt.Errorf("answering invocation %s: %w", id, err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		return fmt.Errorf("the Runtime API refused the answer to invocation %s with status %d", id, resp.StatusCode)
	}
	return nil
}

func (l Loop) url(rest string) string { return "http://" + l.API + invocation + rest }

func (l Loop) client() *http.Client {
	if l.Client != nil {
		return l.Client
	}
	return &http.Client{}
}

func (l Loop) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

func (l Loop) margin() time.Duration {
	if l.Margin > 0 {
		return l.Margin
	}
	return DefaultMargin
}

func (l Loop) maxStream() int64 {
	if l.MaxStream > 0 {
		return l.MaxStream
	}
	return DefaultMaxStream
}
