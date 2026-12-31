// Package lambdart is the Lambda Runtime API loop of the runtime image. It reads each invocation from the Runtime API
// and answers it, after sorting it into one kind with one handler each. A request to the function address (a function
// URL event signed with IAM) is sent to the guard on the loopback, and the guard's answer is streamed back with the
// Runtime API's streaming response protocol, so one long answer can last until Lambda's 15 minute ceiling. A request
// through the API Gateway HTTP front door is sent to the guard under the same header, key and caller-address rules and
// answered buffered, since an HTTP API does not stream. A WebSocket API route event is answered for $connect and
// $disconnect, and a $default message is posted to the guard's broadcaster. A scheduler wake is handed to the guard's
// wake handler through the Wake seam, and the location gate's control event to the guard's own command through the
// Control seam. The driver's own warm-up ping gets the image's fixed answer once the guard serves. An invocation of
// any other kind is answered on the Runtime API's error path, never with the fixed answer. It uses the standard
// library alone.
package lambdart

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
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
// the fixed answer the driver's warm-up ping gets. Client, Now, Margin, MaxStream and Logf default to a client with no
// timeout, the system clock, DefaultMargin, DefaultMaxStream and the standard logger.
type Loop struct {
	API       string
	Guard     string
	Fallback  []byte
	Client    *http.Client
	Now       func() time.Time
	Margin    time.Duration
	MaxStream int64
	Logf      func(format string, args ...any)
	// Wake hands a scheduler wake to the guard's wake handler; nil reports every wake as failed.
	Wake WakeFunc
	// Control hands a control event to the guard; nil refuses every one.
	Control ControlFunc
	// Ready waits until the guard serves, so the ping's answer says so; nil takes it as serving. Ended closes once the
	// guard ended; nil never does.
	Ready func(ctx context.Context) error
	Ended <-chan struct{}
}

// ErrGuardEnded says the loop stopped because the guard ended, so Lambda starts a new copy for the next invocation.
var ErrGuardEnded = errors.New("lambdart: the guard ended")

// Run answers invocations until the context ends, or until the guard ended and the invocation it had is answered: a
// control of the location gate needs no serving guard, so it is still done. A Runtime API that cannot be reached is
// tried again after a pause.
func (l Loop) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		if err := l.Once(ctx); err != nil && ctx.Err() == nil {
			select {
			case <-ctx.Done():
			case <-time.After(100 * time.Millisecond):
			}
		}
		select {
		case <-l.Ended:
			return ErrGuardEnded
		default:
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
	switch next.kind() {
	case kindFunctionAddress:
		return l.stream(ctx, next)
	case kindFrontDoor:
		return l.frontDoor(ctx, next)
	case kindSocket:
		return l.socket(ctx, next)
	case kindWake:
		return l.runWake(ctx, next)
	case kindControl:
		return l.runControl(ctx, next)
	case kindPing:
		return l.ping(ctx, next)
	case kindUnknown:
	}
	return l.unknown(ctx, next)
}

// kind is what an invocation is, as far as the bootstrap knows how to answer it.
type kind int

// The kinds of invocation, each with its own handler. kindUnknown is every event no handler knows.
const (
	kindUnknown kind = iota
	kindFunctionAddress
	kindFrontDoor
	kindSocket
	kindWake
	kindPing
	kindControl
)

// PingEvent is the driver's own warm-up event (Driver.Wake), the one event that keeps the image's fixed answer. The
// driver sends it, the classifier reads it and the Lambda proofs post it, so the three cannot drift apart.
const PingEvent = `{"baori":"wake"}`

// invoked is one invocation as the Runtime API handed it over: its event, and the event's top-level keys, which the
// classifier and the unknown-event log read. An event that is not a JSON object has no keys and is unknown.
type invoked struct {
	id       string
	deadline time.Time
	event    event
	keys     map[string]json.RawMessage
	raw      []byte
}

// kind sorts the invocation by its shape. A function address request and a front door request both carry payload
// 2.0; their requestContext tells them apart.
func (next invoked) kind() kind {
	switch {
	case next.keys == nil:
		return kindUnknown
	case next.event.functionAddress():
		return kindFunctionAddress
	case next.event.frontDoor():
		return kindFrontDoor
	case next.event.socket() && routed(next.event.Context.RouteKey):
		return kindSocket
	case next.wake():
		return kindWake
	case next.ping():
		return kindPing
	case next.control():
		return kindControl
	}
	return kindUnknown
}

// ping says whether the invocation is exactly PingEvent: one key, baori, holding wake.
func (next invoked) ping() bool {
	value, ok := next.keys["baori"]
	return ok && len(next.keys) == 1 && `{"baori":`+string(value)+`}` == PingEvent
}

// ping answers the warm-up ping with the fixed answer once the guard serves. A guard that ended, or is not ready before
// the invocation's time is up, is an error, so AWS sends an asynchronous ping again.
func (l Loop) ping(ctx context.Context, next invoked) error {
	bounded, cancel := l.bounded(ctx, next)
	defer cancel()
	if l.Ready != nil && l.Ready(bounded) != nil {
		return l.fail(ctx, next.id, errGuardNotReady)
	}
	return l.post(ctx, next.id, "/response", jsonType, l.Fallback, nil)
}

// unknown logs the top-level keys of an event no handler knows, never their values, and answers it on the Runtime
// API's error path.
func (l Loop) unknown(ctx context.Context, next invoked) error {
	keys := make([]string, 0, len(next.keys))
	for key := range next.keys {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	l.logf("lambdart: invocation %s is of no kind the runtime knows; its keys are %q", next.id, keys)
	return l.fail(ctx, next.id, errUnknownEvent)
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
	next := invoked{id: resp.Header.Get(headerRequestID), raw: body}
	if next.id == "" {
		return invoked{}, errors.New("the Runtime API gave an invocation with no request id")
	}
	if ms, err := strconv.ParseInt(resp.Header.Get(headerDeadline), 10, 64); err == nil {
		next.deadline = time.UnixMilli(ms)
	}
	if json.Unmarshal(body, &next.keys) == nil && next.keys != nil {
		_ = json.Unmarshal(body, &next.event)
	} else {
		next.keys = nil
	}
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

// client is the client the guard and the Runtime API are called with. It follows no redirect: one the guard answers,
// as the console's sign-in does, is the caller's to follow.
func (l Loop) client() *http.Client {
	client := http.Client{}
	if l.Client != nil {
		client = *l.Client
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &client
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

func (l Loop) logf(format string, args ...any) {
	if l.Logf != nil {
		l.Logf(format, args...)
		return
	}
	log.Printf(format, args...)
}

func (l Loop) maxStream() int64 {
	if l.MaxStream > 0 {
		return l.MaxStream
	}
	return DefaultMaxStream
}
