package connector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"mime"
	"net/http"
	"net/http/httptrace"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendorwire"
	"github.com/baori-ai/baori/runtime/internal/ratelimit"
)

// The bounds of the waits between attempts of a tool call.
const (
	firstBackoff = 500 * time.Millisecond
	lastBackoff  = 10 * time.Second
)

// outcome is what one attempt gave: an output, or a failure that is stated, worth another attempt, or unknown
// because the request left and no usable answer came back.
type outcome struct {
	output  any
	status  int
	err     error
	retry   bool
	unknown bool
	replay  bool
	wait    time.Duration
	hold    time.Duration
}

// attempts sends a call as its policy allows. A read retries a transient failure inside the step's time. A write
// gets one attempt, unless it carries an idempotency key: then it retries a transient failure with the same key and
// body, and asks once more after an unknown outcome. Once any attempt of a write is unknown, the call ends unknown, a
// plain error so it parks, unless a later answer succeeds and passes the output schema.
func (e *Executor) attempts(ctx context.Context, c *call) (any, int, error) {
	reasked, unknown := false, false
	for {
		c.attempts++
		got := e.attempt(ctx, c)
		if got.err == nil {
			return got.output, got.status, nil
		}
		if got.replay {
			continue
		}
		unknown = unknown || got.unknown && c.write()
		if !again(c, got, &reasked) {
			return nil, got.status, final(c, got.err, unknown)
		}
		wait := waitFor(c.attempts, got)
		if deadline, set := ctx.Deadline(); set && deadline.Sub(e.now()) <= wait {
			return nil, got.status, final(c, e.timeLimit(c, got.err), unknown)
		}
		if err := e.wait(ctx, wait); err != nil {
			return nil, got.status, final(c, e.timeLimit(c, got.err), unknown)
		}
	}
}

// again says whether a failed attempt is followed by another: a transient failure within the retries, for a read
// or a write with an idempotency key, and an unknown write with a key asked once more.
func again(c *call, got outcome, reasked *bool) bool {
	if got.unknown && c.write() {
		once := c.reaskable && !*reasked
		*reasked = true
		return once
	}
	return got.retry && c.attempts <= c.policy.Retries && (!c.write() || c.reaskable)
}

// final is the error a call ends with: a write that was unknown at any attempt stays a plain error, so it parks,
// whatever the later attempts answered; everything else is stated.
func final(c *call, err error, unknown bool) error {
	var failure *Failure
	if !unknown {
		if errors.As(err, &failure) {
			return failure
		}
		return stated(err)
	}
	if errors.As(err, &failure) {
		return fmt.Errorf("connection %s: tool %s may have run at an earlier attempt, so its outcome is unknown; "+
			"the last answer: %s", c.tool.Connection, c.grant, failure.Message)
	}
	return err
}

func (e *Executor) timeLimit(c *call, last error) error {
	return fmt.Errorf("connection %s: tool %s reached the step's time limit after %d attempts; the last failure: %s",
		c.tool.Connection, c.grant, c.attempts, c.signIn.Secrets().Text(last.Error()))
}

// backoff is the wait before the next attempt: what Retry-After says, or a capped exponential wait with jitter.
func backoff(attempt int, stated time.Duration) time.Duration {
	if stated > 0 {
		return min(stated, longestWait)
	}
	wait := min(firstBackoff<<(attempt-1), lastBackoff)
	return wait/2 + rand.N(wait/2+1) //nolint:gosec // jitter, not a secret
}

// waitFor is the wait before the next attempt: the wait a vendor states exactly, else the backoff.
func waitFor(attempt int, got outcome) time.Duration {
	if got.hold > 0 {
		return got.hold
	}
	return backoff(attempt, got.wait)
}

func (e *Executor) attempt(ctx context.Context, c *call) outcome {
	bounded, cancel := context.WithTimeout(ctx, c.policy.Attempt(ctx, e.now()))
	defer cancel()
	var sent atomic.Bool
	traced := httptrace.WithClientTrace(bounded, &httptrace.ClientTrace{WroteHeaders: func() { sent.Store(true) }})
	request, err := http.NewRequestWithContext(traced, c.out.method, c.out.address, bytes.NewReader(c.out.body))
	if err != nil {
		return outcome{err: stated(fmt.Errorf("connection %s: the request cannot be made", c.tool.Connection))}
	}
	for name, fixed := range e.Source.Table.Connections[c.tool.Connection].Headers {
		request.Header.Set(name, fixed)
	}
	for name, fixed := range c.out.headers {
		request.Header.Set(name, fixed)
	}
	if c.out.media != "" {
		request.Header.Set("Content-Type", c.out.media)
	}
	if err := c.signIn.Sign(request); err != nil {
		return outcome{err: stated(err)}
	}
	c.signed = request
	response, err := e.toolDoer(c.tool.Connection, c.policy.MaxAnswer).Do(request)
	if err != nil {
		return e.unsent(ctx, bounded, c, err, sent.Load())
	}
	defer func() { _ = response.Body.Close() }()
	ratelimit.Answered(ctx, response.StatusCode)
	return e.toolAnswer(c, response)
}

// unsent sorts a request with no answer: refused by the fence or never written is known not sent; written and then
// timed out or dropped is unknown.
func (e *Executor) unsent(ctx, bounded context.Context, c *call, err error, sent bool) outcome {
	name := c.tool.Connection
	switch {
	case errors.Is(err, connections.ErrFenced) || errors.Is(err, connections.ErrHostRefused):
		return outcome{err: stated(fmt.Errorf("connection %s: the call was refused before it left: %w", name, err))}
	case errors.Is(err, connections.ErrTooLarge):
		return outcome{err: fmt.Errorf("connection %s: %w", name, connections.ErrTooLarge), unknown: true}
	case ctx.Err() != nil:
		return outcome{
			err:     fmt.Errorf("connection %s: tool %s reached the step's time limit", name, c.grant),
			unknown: sent,
		}
	case !sent:
		return outcome{err: fmt.Errorf("connection %s: the call did not leave", name), retry: true}
	case bounded.Err() != nil:
		return outcome{
			err:   fmt.Errorf("connection %s: the call took longer than its attempt allows", name),
			retry: true, unknown: true,
		}
	}
	return outcome{
		err:   fmt.Errorf("connection %s: the connection dropped before the answer came", name),
		retry: true, unknown: true,
	}
}

func (e *Executor) toolAnswer(c *call, response *http.Response) outcome {
	name, status := c.tool.Connection, response.StatusCode
	data, err := io.ReadAll(response.Body)
	if err != nil {
		too := errors.Is(err, connections.ErrTooLarge)
		message := "the answer broke off before its end"
		if too {
			message = connections.ErrTooLarge.Error()
		}
		return outcome{
			status: status, err: fmt.Errorf("connection %s: %s", name, message), unknown: true,
			retry: !too,
		}
	}
	if status >= 300 && status <= 399 {
		err := fmt.Errorf("connection %s: %w: it answered %d and the guard follows no redirect", name, errRedirect,
			status)
		if c.write() {
			return outcome{status: status, err: err, unknown: true}
		}
		return outcome{status: status, err: stated(err)}
	}
	if shaped, ok := e.vendorStatus(c, response, data); ok {
		return shaped
	}
	if refused, ok := e.refusedStatus(c, response, data); ok {
		return refused
	}
	return e.success(c, response, data)
}

// refusedStatus reads an answer that is not a success: a redirect, a refusal, a rate limit or a server failure.
func (e *Executor) refusedStatus(c *call, response *http.Response, data []byte) (outcome, bool) {
	name, status := c.tool.Connection, response.StatusCode
	switch {
	case status == http.StatusTooManyRequests:
		if wait, once := limitedOnce(response, data); once {
			return outcome{status: status, wait: wait, err: stated(fmt.Errorf(
				"connection %s: the far side answered %d, rate limited. Try again in %s", name, status, wait))}, true
		}
		return outcome{status: status, retry: true, wait: waitOf(response, e.now()), err: stated(fmt.Errorf(
			"connection %s: the far side answered %d, rate limited", name, status))}, true
	case status == http.StatusUnauthorized && c.signIn.person():
		return e.renewed(c), true
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return outcome{status: status, err: stated(turnedAway(name, response, data))}, true
	case status >= 400 && status <= 499:
		return outcome{status: status, err: stated(fmt.Errorf("connection %s: the far side answered %d", name,
			status))}, true
	case status >= 500:
		return e.serverFailed(c, response), true
	}
	return outcome{}, false
}

// turnedAway says why a 401 or 403 refused a call. A 403 that names a missing scope or a forbidden record took the
// sign-in, so its credentials are not blamed; anything else is a sign-in fault.
func turnedAway(name string, response *http.Response, data []byte) error {
	cause := vendorwire.NoCause
	if response.StatusCode == http.StatusForbidden {
		cause = vendorwire.ForbiddenCause(response.Header, data)
	}
	switch cause {
	case vendorwire.NoCause:
		return fmt.Errorf("%w: connection %s was refused (%d). Check its credentials", ErrSignIn, name,
			response.StatusCode)
	case vendorwire.MissingScope:
		return fmt.Errorf("connection %s was refused (403): it signed in, but it lacks a scope this call needs. Give it "+
			"that scope at the vendor, then sign it in again", name)
	case vendorwire.ForbiddenRecord:
	}
	return fmt.Errorf("connection %s was refused (403): it signed in, but it has no right to this record or place. Give "+
		"it access there at the vendor", name)
}

// renewed answers a 401 to a person's call: the token is renewed once, and only a read is sent again with it; a
// second 401, or a write, ends the call with a sentence.
func (e *Executor) renewed(c *call) outcome {
	status := http.StatusUnauthorized
	if c.renewed {
		return outcome{status: status, err: stated(c.signIn.Refuse(c.signed))}
	}
	c.renewed = true
	if err := c.signIn.Renew(c.signed.Context(), c.signed); err != nil {
		return outcome{status: status, err: stated(err)}
	}
	if c.write() {
		return outcome{status: status, err: stated(fmt.Errorf("%w: connection %s refused the sign-in (401) and it "+
			"was renewed; tool %s writes, so the call is not sent again. Run it again", ErrSignIn, c.tool.Connection,
			c.grant))}
	}
	return outcome{status: status, replay: true, err: ErrSignIn}
}

// serverFailed reads a server failure: 502, 503 and 504 are transient; any other leaves the outcome unknown.
func (e *Executor) serverFailed(c *call, response *http.Response) outcome {
	status := response.StatusCode
	retry := status == http.StatusBadGateway || status == http.StatusServiceUnavailable ||
		status == http.StatusGatewayTimeout
	return outcome{
		status: status, retry: retry, unknown: !retry || c.write() && !c.reaskable,
		wait: waitOf(response, e.now()), err: fmt.Errorf("connection %s: the far side answered %d", c.tool.Connection,
			status),
	}
}

func waitOf(response *http.Response, now time.Time) time.Duration {
	if strings.TrimSpace(response.Header.Get("Retry-After")) == "" {
		return 0
	}
	return retryAfter(response.Header.Get("Retry-After"), now)
}

func (e *Executor) success(c *call, response *http.Response, data []byte) outcome {
	name, status := c.tool.Connection, response.StatusCode
	if len(data) == 0 {
		return outcome{status: status, output: headersOf(c, response)}
	}
	media, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	var output any
	if media != mediaJSON && !strings.HasSuffix(media, "+json") {
		output = map[string]any{FieldContent: string(data), FieldMediaType: response.Header.Get("Content-Type")}
	} else if err := json.Unmarshal(data, &output); err != nil {
		return outcome{status: status, unknown: true, err: fmt.Errorf("connection %s: %w: it cannot be read", name,
			ErrAnswer)}
	} else if output, err = readOf(c, output); err != nil {
		return outcome{status: status, err: stated(fmt.Errorf("connection %s: %w", name, err))}
	}
	if failed := c.tool.Request.Failed; failed != nil {
		if reason, ok := failedBy(failed, output); ok {
			cleaned := c.signIn.Secrets().Text(reason)
			return outcome{status: status, err: &Failure{Untrusted: true, Message: fmt.Sprintf(
				"connection %s: tool %s answered that it failed, in its own words, which are not trusted: %s",
				name, c.grant, cleaned)}}
		}
	}
	if err := checkOutput(c.tool, output); err != nil {
		return outcome{status: status, unknown: true, err: fmt.Errorf("connection %s: %w", name, err)}
	}
	return outcome{status: status, output: output}
}

func failedBy(failed *connections.Failed, output any) (string, bool) {
	fields, _ := output.(map[string]any)
	value, present := fields[failed.Field]
	if !present || fmt.Sprint(value) != fmt.Sprint(failed.Equals) {
		return "", false
	}
	reason, _ := fields[failed.Reason].(string)
	if reason == "" {
		reason = failed.Field + " is " + strconv.Quote(fmt.Sprint(failed.Equals))
	}
	return reason, true
}
