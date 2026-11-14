package connections

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// ErrTooLarge marks an answer larger than its connection's largest answer, refused before any of it is read.
var ErrTooLarge = errors.New("the answer is larger than the connection allows")

// The safe defaults of a connection that declares no live policy.
const (
	DefaultTimeout   = 30 * time.Second
	DefaultRetries   = 2
	DefaultMaxAnswer = 1 << 20
)

// Policy is a connection's live call policy with every default filled in but the timeout, which is zero when the
// connection declares none.
type Policy struct {
	Timeout           time.Duration
	Retries           int
	MaxAnswer         int64
	Ports             []int
	IdempotencyHeader string
}

// Policy is the live policy of a connection: what it declares, and the safe default for anything it does not.
func (t *Table) Policy(name string) Policy {
	policy := Policy{Retries: DefaultRetries, MaxAnswer: DefaultMaxAnswer, Ports: []int{443}}
	declared := t.Connections[name].Live
	if declared == nil {
		return policy
	}
	if parsed, err := plan.ParseDuration(declared.Timeout); err == nil && parsed.Value > 0 {
		policy.Timeout = parsed.Value
	}
	if declared.Retries != nil {
		policy.Retries = *declared.Retries
	}
	if declared.MaxAnswer > 0 {
		policy.MaxAnswer = declared.MaxAnswer
	}
	if len(declared.Ports) > 0 {
		policy.Ports = slices.Clone(declared.Ports)
	}
	policy.IdempotencyHeader = declared.IdempotencyHeader
	return policy
}

// Attempt is how long one attempt may take: the declared timeout or the time the caller has left, whichever is
// shorter. With no timeout declared it is the time the caller has left, and the default only when the caller sets
// no deadline.
func (p Policy) Attempt(ctx context.Context, now time.Time) time.Duration {
	deadline, set := ctx.Deadline()
	switch {
	case !set && p.Timeout == 0:
		return DefaultTimeout
	case !set:
		return p.Timeout
	case p.Timeout == 0:
		return deadline.Sub(now)
	}
	return min(p.Timeout, deadline.Sub(now))
}

type capped struct {
	connection string
	body       io.ReadCloser
	left       int64
	limit      int64
}

func (c *capped) Read(into []byte) (int, error) {
	if c.left < 0 {
		return 0, c.refused()
	}
	if int64(len(into)) > c.left+1 {
		into = into[:c.left+1]
	}
	read, err := c.body.Read(into)
	c.left -= int64(read)
	if c.left < 0 {
		return read + int(c.left), c.refused()
	}
	return read, err
}

func (c *capped) refused() error {
	return fmt.Errorf("%w: connection %s answered more than %d bytes", ErrTooLarge, c.connection, c.limit)
}

func (c *capped) Close() error {
	return c.body.Close()
}

// capAnswer refuses an answer that states a length past the limit, and stops reading one that runs past it.
func capAnswer(connection string, response *http.Response, limit int64) (*http.Response, error) {
	if response.ContentLength > limit {
		_ = response.Body.Close()
		return nil, fmt.Errorf("%w: connection %s answered %d bytes and allows %d", ErrTooLarge, connection,
			response.ContentLength, limit)
	}
	response.Body = &capped{connection: connection, body: response.Body, left: limit, limit: limit}
	return response, nil
}
