package connector

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendorwire"
	"github.com/baori-ai/baori/runtime/internal/ratelimit"
)

// ErrBound marks a source call not sent because the calls one document may take are spent, so the document is cut.
var ErrBound = errors.New("the calls one document may take are spent")

// Budget bounds the attempts the source calls under one context send, each retry after a rate limit counted as one.
type Budget struct {
	mu   sync.Mutex
	left int
}

type budgetKey struct{}

// WithBudget gives a context whose source calls send at most calls attempts, and the budget they spend.
func WithBudget(ctx context.Context, calls int) (context.Context, *Budget) {
	budget := &Budget{left: calls}
	return context.WithValue(ctx, budgetKey{}, budget), budget
}

// Spend takes one attempt from the context's budget and says whether one was left. A context with no budget always
// has one.
func Spend(ctx context.Context) bool {
	budget, ok := ctx.Value(budgetKey{}).(*Budget)
	if !ok {
		return true
	}
	budget.mu.Lock()
	defer budget.mu.Unlock()
	if budget.left <= 0 {
		return false
	}
	budget.left--
	return true
}

// Left is how many attempts the budget has left.
func (b *Budget) Left() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.left
}

// spent says whether the context carries a budget with no attempt left, so a retry is not waited for.
func spent(ctx context.Context) bool {
	budget, ok := ctx.Value(budgetKey{}).(*Budget)
	return ok && budget.Left() == 0
}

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
	renewed := false
	for attempt := 0; ; attempt++ {
		answer, retryAfter, err := e.budgeted(ctx, signIn, tool, connection, address, body)
		var refused *unauthorized
		if errors.As(err, &refused) {
			if renewed {
				return nil, signIn.Refuse(refused.request)
			}
			renewed = true
			if err := signIn.Renew(ctx, refused.request); err != nil {
				return nil, err
			}
			continue
		}
		if retryAfter < 0 || attempt >= e.retries() {
			return answer, err
		}
		e.count(func(t *Tally) { t.Retries++ })
		if err := e.wait(ctx, retryAfter); err != nil {
			return nil, stated(fmt.Errorf("connection %s: the call was stopped while waiting to retry", tool.Connection))
		}
	}
}

// budgeted sends one attempt the context's budget pays for, counted, and ends the call when the budget cannot pay for
// a retry, so no wait is spent on one.
func (e *Executor) budgeted(
	ctx context.Context, signIn *SignIn, tool connections.Tool, connection connections.Connection, address string,
	body []byte,
) (any, time.Duration, error) {
	if !Spend(ctx) {
		return nil, -1, fmt.Errorf("connection %s: %w", tool.Connection, ErrBound)
	}
	e.count(func(t *Tally) { t.Calls++ })
	answer, retryAfter, err := e.once(ctx, signIn, tool, connection, address, body)
	if retryAfter >= 0 && spent(ctx) {
		return nil, -1, fmt.Errorf("connection %s: %w", tool.Connection, ErrBound)
	}
	return answer, retryAfter, err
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
	request, err := http.NewRequestWithContext(bounded, tool.Method, address, bytes.NewReader(body))
	if err != nil {
		return nil, -1, fmt.Errorf("connection %s: the request cannot be made", tool.Connection)
	}
	for name, fixed := range connection.Headers {
		request.Header.Set(name, fixed)
	}
	if err := signIn.Sign(request); err != nil {
		return nil, -1, err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := e.follow(bounded, tool.Connection, request)
	if errors.Is(err, errRedirect) {
		return nil, -1, fmt.Errorf("connection %s: %w", tool.Connection, err)
	}
	if err != nil {
		return nil, time.Second, e.unanswered(ctx, bounded, tool.Connection, timeout, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusUnauthorized && signIn.person() {
		return nil, -1, &unauthorized{request: request}
	}
	ratelimit.Answered(ctx, response.StatusCode)
	return e.answerOf(tool, response)
}

func (e *Executor) unanswered(ctx, bounded context.Context, connection string, timeout time.Duration, err error) error {
	if bounded.Err() != nil && ctx.Err() == nil {
		e.count(func(t *Tally) { t.Timeouts++ })
		return fmt.Errorf("connection %s: the call took longer than %s", connection, timeout)
	}
	return fmt.Errorf("connection %s: the call did not answer: %w", connection, err)
}

// unauthorized is a 401 to a person's read, which is renewed once and sent again.
type unauthorized struct {
	request *http.Request
}

func (u *unauthorized) Error() string {
	return "the far side refused the sign-in (401)"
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
		if err := e.Source.Table.ReachHTTP(connection, next.Hostname()); err != nil {
			return nil, fmt.Errorf("%w: %w", errRedirect, err)
		}
		request, err = http.NewRequestWithContext(ctx, http.MethodGet, next.String(), http.NoBody)
		if err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("%w: it redirected too many times", errRedirect)
}

// serverFor is the server a tool is called at: the one its operation names for itself, else the connection's.
func serverFor(connection string, tool connections.Tool) string {
	if tool.Request != nil && tool.Request.Server != "" {
		return tool.Request.Server
	}
	return connection
}

// composeMessage writes a compose tool's message from its bound fields, from the address the signed-in account's own
// sender answer names, and makes it the body. Any other tool is left as it is.
func (e *Executor) composeMessage(ctx context.Context, c *call, input map[string]any) error {
	message := c.tool.Request.Message
	if message == nil || message.Kind != connections.MessageCompose || message.Sender == nil {
		return nil
	}
	from, err := e.senderOf(ctx, c, message.Sender)
	if err != nil {
		return stated(fmt.Errorf("connection %s: tool %s: %w", c.tool.Connection, c.grant,
			errors.New(c.signIn.Secrets().Text(err.Error()))))
	}
	body, err := vendorwire.Composed(message, input, from, c.operation, e.now())
	if err != nil {
		return stated(fmt.Errorf("connection %s: tool %s: %w", c.tool.Connection, c.grant, err))
	}
	c.out.body, c.out.media = body, mediaJSON
	return nil
}

// senderOf asks the sender address, signed in as the run's person, for the account's own address.
func (e *Executor) senderOf(ctx context.Context, c *call, sender *connections.Sender) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, sender.Address, nil)
	if err != nil {
		return "", err
	}
	if err := c.signIn.Sign(request); err != nil {
		return "", err
	}
	response, err := e.toolDoer(c.tool.Connection, c.policy.MaxAnswer).Do(request)
	if err != nil {
		return "", fmt.Errorf("the sender address did not answer: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the sender address answered %d, so nothing was sent", response.StatusCode)
	}
	return vendorwire.SenderOf(data, sender.Field)
}

// readOf decodes a read tool's message into its headers and plain text. Any other answer is given as it is.
func readOf(c *call, output any) (any, error) {
	message := c.tool.Request.Message
	if message == nil || message.Kind != connections.MessageRead {
		return output, nil
	}
	return vendorwire.Decoded(message, output)
}

// vendorStatus reads the answers a vendor shapes its own way: Google's rate limit answered 403 and GitHub's answered
// 403 or 429, retried for a read only, GitHub's after the wait it states, and the status a write's idempotency names
// for a key used already, read as the write made.
func (e *Executor) vendorStatus(c *call, response *http.Response, data []byte) (outcome, bool) {
	idempotency, status := c.tool.Request.Idempotency, response.StatusCode
	if wait, limited := vendorwire.GitHubWait(status, response.Header, data, e.now()); limited {
		return outcome{status: status, retry: !c.write(), hold: wait, err: stated(fmt.Errorf(
			"connection %s: the far side answered %d, rate limited. Try again in %s", c.tool.Connection, status,
			wait))}, true
	}
	switch {
	case status == http.StatusForbidden && vendorwire.RateLimited(data):
		return outcome{status: status, retry: !c.write(), err: stated(fmt.Errorf(
			"connection %s: the far side answered %d, rate limited", c.tool.Connection, status))}, true
	case c.write() && idempotency != nil && idempotency.Duplicate == status && idempotency.Field != "":
		made := map[string]any{idempotency.Field: vendorwire.KeyOf(idempotency, c.operation)}
		return outcome{status: status, output: made}, true
	}
	return outcome{}, false
}
