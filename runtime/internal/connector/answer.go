package connector

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

// mediaJSON is the media type of a JSON body.
const mediaJSON = "application/json"

// kindOfStatus is the kind of failure an answer a source tells apart stands for, or nil.
func kindOfStatus(status int) error {
	switch status {
	case http.StatusGone:
		return ErrGone
	case http.StatusBadRequest, http.StatusNotFound, http.StatusNotAcceptable:
		return ErrNotGiven
	}
	return nil
}

// sourceError is a failed source call in a sentence that holds no secret, still telling its kind apart.
type sourceError struct {
	message string
	cause   error
}

func (e *sourceError) Error() string { return e.message }

func (e *sourceError) Unwrap() error { return e.cause }

func (e *Executor) answerOf(tool connections.Tool, response *http.Response) (any, time.Duration, error) {
	data, _ := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if wait, err := e.refusal(tool.Connection, response); err != nil {
		return nil, wait, err
	}
	media, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if media != mediaJSON {
		return map[string]any{FieldContent: string(data), FieldMediaType: response.Header.Get("Content-Type")}, -1, nil
	}
	var output any
	if err := json.Unmarshal(data, &output); err != nil {
		return nil, -1, fmt.Errorf("connection %s: %w: it cannot be read", tool.Connection, ErrAnswer)
	}
	if err := checkOutput(tool, output); err != nil {
		return nil, -1, fmt.Errorf("connection %s: %w", tool.Connection, err)
	}
	return output, -1, nil
}

// refusal reads an answer that is not a success: how long to wait before a retry, or -1 when it is final, and the
// failure with its kind.
func (e *Executor) refusal(connection string, response *http.Response) (time.Duration, error) {
	switch status := response.StatusCode; {
	case status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable:
		e.count(func(t *Tally) { t.Waits++ })
		return retryAfter(response.Header.Get("Retry-After"), e.now()), stated(fmt.Errorf(
			"connection %s: the far side answered %d, rate limited, more times than the guard retries",
			connection, status))
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return -1, stated(fmt.Errorf("%w: connection %s in .baori/connections.json was refused (%d). Sign in "+
			"again or check its credentials", ErrSignIn, connection, status))
	case status < 200 || status > 299:
		kind := kindOfStatus(status)
		if kind == nil {
			return -1, stated(fmt.Errorf("connection %s: the far side answered %d", connection, status))
		}
		return -1, stated(fmt.Errorf("%w: connection %s answered %d", kind, connection, status))
	}
	return -1, nil
}

func (e *Executor) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// The headers a rate limit names its wait in when it sends no Retry-After: HubSpot's window, HighLevel's burst
// window, daily count left and the milliseconds until the daily window ends, and the seconds of RateLimit-Reset.
const (
	rateInterval = "X-HubSpot-RateLimit-Interval-Milliseconds"
	burstWindow  = "X-RateLimit-Interval-Milliseconds"
	dailyLeft    = "X-RateLimit-Daily-Remaining"
	dailyReset   = "X-RateLimit-Daily-Reset"
	resetSeconds = "RateLimit-Reset"
)

// limitedOnce reports a 429 the far side asks not to be retried in a loop: it names no Retry-After and carries a rate
// limit window, the seconds of a RateLimit-Reset header or a retryAfter body field, as Perspective sends, or HubSpot's
// RATE_LIMIT error type. The wait is that window, HighLevel's daily reset when its daily count is spent, or one
// second. Any other 429 is retried a bounded number of times as before.
func limitedOnce(response *http.Response, data []byte) (time.Duration, bool) {
	if strings.TrimSpace(response.Header.Get("Retry-After")) != "" {
		return 0, false
	}
	if strings.TrimSpace(response.Header.Get(dailyLeft)) == "0" {
		if wait, ok := millisIn(response, dailyReset); ok {
			return wait, true
		}
	}
	for _, header := range []string{rateInterval, burstWindow} {
		if wait, ok := millisIn(response, header); ok {
			return min(wait, longestWait), true
		}
	}
	if seconds, err := strconv.Atoi(strings.TrimSpace(response.Header.Get(resetSeconds))); err == nil && seconds > 0 {
		return min(time.Duration(seconds)*time.Second, longestWait), true
	}
	var answer struct {
		ErrorType  string  `json:"errorType"`
		RetryAfter float64 `json:"retryAfter"`
	}
	if json.Unmarshal(data, &answer) != nil {
		return 0, false
	}
	if answer.RetryAfter > 0 {
		return min(time.Duration(answer.RetryAfter*float64(time.Second)), longestWait), true
	}
	return time.Second, answer.ErrorType == "RATE_LIMIT"
}

func millisIn(response *http.Response, header string) (time.Duration, bool) {
	millis, err := strconv.Atoi(strings.TrimSpace(response.Header.Get(header)))
	return time.Duration(millis) * time.Millisecond, err == nil && millis > 0
}

// retryAfter reads a Retry-After of seconds or a date, never longer than a minute, and a second when it says nothing.
func retryAfter(value string, now time.Time) time.Duration {
	wait := time.Second
	if seconds, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && seconds >= 0 {
		wait = time.Duration(seconds) * time.Second
	} else if at, err := http.ParseTime(value); err == nil {
		wait = at.Sub(now)
	}
	return min(max(wait, 0), longestWait)
}

// headersOf is an answer with no body, such as a HEAD call's: each header its tool's output schema names, by that
// lowercase name, and no other.
func headersOf(c *call, response *http.Response) map[string]any {
	output := map[string]any{}
	var described struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	_ = json.Unmarshal(c.tool.Output, &described)
	for name := range described.Properties {
		if value := response.Header.Get(name); value != "" {
			output[name] = value
		}
	}
	return output
}
