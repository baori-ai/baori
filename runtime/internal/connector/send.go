package connector

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

func (e *Executor) retries() int {
	if e.Retries > 0 {
		return e.Retries
	}
	return defaultRetries
}

func (e *Executor) wait(ctx context.Context, wait time.Duration) error {
	if e.Sleep != nil {
		return e.Sleep(ctx, wait)
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (e *Executor) send(
	ctx context.Context, signIn *SignIn, tool connections.Tool, connection connections.Connection, address string,
	body []byte,
) (any, error) {
	for attempt := 0; ; attempt++ {
		e.count(func(t *Tally) { t.Calls++ })
		answer, retryAfter, err := e.once(ctx, signIn, tool, connection, address, body)
		if retryAfter < 0 || attempt >= e.retries() {
			return answer, err
		}
		e.count(func(t *Tally) { t.Retries++ })
		if err := e.wait(ctx, retryAfter); err != nil {
			return nil, stated(fmt.Errorf("connection %s: the call was stopped while waiting to retry", tool.Connection))
		}
	}
}

// once sends one attempt and says how long to wait before the next one, or -1 when the attempt is final.
func (e *Executor) once(
	ctx context.Context, signIn *SignIn, tool connections.Tool, connection connections.Connection, address string,
	body []byte,
) (any, time.Duration, error) {
	timeout := e.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	bounded, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	header, value, err := signIn.Header(bounded)
	if err != nil {
		return nil, -1, err
	}
	request, err := http.NewRequestWithContext(bounded, tool.Method, address, bytes.NewReader(body))
	if err != nil {
		return nil, -1, fmt.Errorf("connection %s: the request cannot be made", tool.Connection)
	}
	for name, fixed := range connection.Headers {
		request.Header.Set(name, fixed)
	}
	request.Header.Set(header, value)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := e.follow(bounded, tool.Connection, request)
	if errors.Is(err, errRedirect) {
		return nil, -1, fmt.Errorf("connection %s: %w", tool.Connection, err)
	}
	if err != nil {
		if bounded.Err() != nil && ctx.Err() == nil {
			e.count(func(t *Tally) { t.Timeouts++ })
			return nil, time.Second, fmt.Errorf("connection %s: the call took longer than %s", tool.Connection, timeout)
		}
		return nil, time.Second, fmt.Errorf("connection %s: the call did not answer: %w", tool.Connection, err)
	}
	defer func() { _ = response.Body.Close() }()
	return e.answerOf(tool, response)
}

// follow sends a request and follows a redirect to another of the connection's hosts as a plain GET with no
// credential header, so a download address never receives the token.
func (e *Executor) follow(ctx context.Context, connection string, request *http.Request) (*http.Response, error) {
	doer := e.doer(connection)
	for range maxRedirects {
		response, err := doer.Do(request)
		if err != nil || response.StatusCode < 300 || response.StatusCode > 399 {
			return response, err
		}
		_ = response.Body.Close()
		next, err := request.URL.Parse(response.Header.Get("Location"))
		if err != nil || next.Scheme != "https" {
			return nil, fmt.Errorf("%w: the address is not https", errRedirect)
		}
		if err := e.Source.Table.Reach(connection, next.Hostname()); err != nil {
			return nil, fmt.Errorf("%w: %w", errRedirect, err)
		}
		request, err = http.NewRequestWithContext(ctx, http.MethodGet, next.String(), http.NoBody)
		if err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("%w: it redirected too many times", errRedirect)
}
