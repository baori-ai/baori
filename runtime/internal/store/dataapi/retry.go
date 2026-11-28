package dataapi

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"syscall"
	"time"
)

// The retry of a call that failed on the wire or was told to try again, apart from the resume wait: at most
// maxTries sends in all, none begun after retryWindow from the first send, each after a jittered pause.
const (
	maxTries    = 3
	retryWindow = 5 * time.Second
	retryBase   = 200 * time.Millisecond
)

// The error codes a read or a BeginTransaction may be sent again on, as the AWS RDS Data API ExecuteStatement and
// BeginTransaction error lists name them: ServiceUnavailableError (503) and DatabaseUnavailableException (504).
const (
	unavailableType = "ServiceUnavailableError"
	dbDownType      = "DatabaseUnavailableException"
)

// ErrOutcomeUnknown marks a request that was sent and whose answer was lost. It is never sent again, so the caller
// cannot tell whether it ran.
var ErrOutcomeUnknown = errors.New(
	"outcome unknown: the request was sent and its answer was lost, so it was not sent again")

// unreachableError is a request the HTTP client could not finish. It matches ErrUnreachable and the client error by
// errors.Is and errors.As, while its sentence names the connection and the kind of failure and never the endpoint,
// a header, a credential or a statement.
type unreachableError struct {
	connection string
	kind       string
	unsent     bool
	cause      error
}

func (e *unreachableError) Error() string {
	return fmt.Sprintf("%s: the Data API store %s did not answer (%s); check the cluster and the endpoint in the "+
		"environment", ErrUnreachable.Error(), e.connection, e.kind)
}

func (e *unreachableError) Unwrap() []error { return []error{ErrUnreachable, e.cause} }

// newUnreachable classifies a client error, cutting the URL the client adds to its own error.
func newUnreachable(connection string, err error) *unreachableError {
	return &unreachableError{connection: connection, kind: failureKind(err), unsent: neverSent(err), cause: err}
}

// neverSent says a request provably did not leave: the dial failed before any byte was written.
func neverSent(err error) bool {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return true
	}
	var dns *net.DNSError
	return errors.As(err, &dns)
}

// failureKind names what went wrong in a few plain words, the part of the cause that is safe to show.
func failureKind(err error) string {
	var dns *net.DNSError
	var netErr net.Error
	var tlsHeader tls.RecordHeaderError
	var tlsCert *tls.CertificateVerificationError
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.As(err, &dns):
		return "name lookup failed"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection refused"
	case errors.Is(err, syscall.ECONNRESET):
		return "connection reset"
	case errors.As(err, &tlsHeader), errors.As(err, &tlsCert):
		return "TLS failure"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return "timed out"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "connection closed"
	}
	return "connection error"
}

// transient says an answer is the unavailable error a read may be sent again on: a 503 or 504 with its code.
func transient(answer reply) bool {
	code := codeOf(answer.errorType, answer.body)
	return answer.status == http.StatusServiceUnavailable && code == unavailableType ||
		answer.status == http.StatusGatewayTimeout && code == dbDownType
}

// again spends one try: false when the tries or the window are used up or the context ends, else it waits a
// jittered pause on the injected clock and gives true.
func (t *transport) again(ctx context.Context, tries *int, first time.Time) bool {
	if *tries >= maxTries || !t.cfg.Clock.Now().Before(first.Add(retryWindow)) {
		return false
	}
	pause := retryBase << (*tries - 1)
	pause = pause/2 + rand.N(pause/2+1) //nolint:gosec // jitter for a pause, not a secret
	if t.cfg.Clock.Sleep(ctx, pause) != nil {
		return false
	}
	*tries++
	return true
}

// lost reports a request that was sent and not answered: it keeps the cause and says the outcome is unknown.
func lost(err error) error {
	var unreachable *unreachableError
	if errors.As(err, &unreachable) && !unreachable.unsent {
		return fmt.Errorf("%w: %w", ErrOutcomeUnknown, err)
	}
	return err
}

// resend says a failed send may be tried again: it never left, or the action is a read or a BeginTransaction.
func (t *transport) resend(ctx context.Context, err error, replay bool, tries *int, first time.Time) bool {
	var unreachable *unreachableError
	return errors.As(err, &unreachable) && (unreachable.unsent || replay) && t.again(ctx, tries, first)
}
