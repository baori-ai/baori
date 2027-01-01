package lambdart

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// failure is how a stream that did not end cleanly is reported: a fixed error type and a fixed sentence, never the
// guard's own error text, which could hold a setting or a secret.
type failure int

// The fixed failures a stream can end with.
const (
	errGuardUnreachable failure = iota + 1
	errStreamBroken
	errTimeLimit
	errSizeLimit
	errUnknownEvent
	errBufferedLimit
	errWakeFailed
	errControlRefused
	errControlFailed
	errGuardNotReady
)

// report is the error type and sentence of a failure, as the Runtime API is told it.
type report struct {
	Type    string `json:"errorType"`
	Message string `json:"errorMessage"`
}

// reports is what each failure is told as, a broken stream aside.
func reports() map[failure]report {
	return map[failure]report{
		errGuardUnreachable: {"Baori.GuardUnreachable", "The runtime could not reach its guard."},
		errTimeLimit:        {"Baori.TimeLimit", "The answer reached the invocation's time limit."},
		errSizeLimit:        {"Baori.SizeLimit", "The answer reached the most a streamed answer may hold."},
		errUnknownEvent:     {"Baori.UnknownEvent", "The runtime does not know this kind of invocation."},
		errBufferedLimit:    {"Baori.SizeLimit", "The answer is larger than a buffered answer may hold."},
		errWakeFailed:       {"Baori.WakeFailed", "The guard did not handle the wake."},
		errControlRefused:   {"Baori.ControlRefused", "The runtime does not take this control event."},
		errControlFailed:    {"Baori.ControlFailed", "The guard did not apply the control."},
		errGuardNotReady:    {"Baori.GuardNotReady", "The guard does not serve, so its schedules may not be armed."},
	}
}

func (f failure) report() report {
	if told, ok := reports()[f]; ok {
		return told
	}
	return report{"Baori.StreamBroken", "The answer stopped before it was complete."}
}

// prelude is the first part of a streamed function URL answer: the status, headers and cookies the caller gets.
type prelude struct {
	StatusCode int               `json:"statusCode"`
	Headers    map[string]string `json:"headers"`
	Cookies    []string          `json:"cookies"`
}

// separator ends the prelude: exactly eight NUL bytes.
const separator = "\x00\x00\x00\x00\x00\x00\x00\x00"

// stream sends the function address request to the guard and streams its answer back. A guard that cannot be reached
// before any byte is sent is reported to the Runtime API's error path; once the prelude is sent, a failure is reported
// only in the trailers of the one streamed answer.
func (l Loop) stream(ctx context.Context, next invoked) error {
	bounded, cancel := l.bounded(ctx, next)
	defer cancel()
	req, err := next.event.request(bounded, l.Guard)
	if err != nil {
		return l.fail(ctx, next.id, errGuardUnreachable)
	}
	resp, err := l.client().Do(req)
	if err != nil {
		return l.fail(ctx, next.id, errGuardUnreachable)
	}
	defer func() { _ = resp.Body.Close() }()
	return l.send(ctx, bounded, next.id, resp)
}

// bounded is the context the guard is read under: it ends Margin before the invocation's deadline, so the stream ends
// with its trailers instead of being cut by Lambda.
func (l Loop) bounded(ctx context.Context, next invoked) (context.Context, context.CancelFunc) {
	if next.deadline.IsZero() {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, next.deadline.Add(-l.margin()).Sub(l.now()))
}

// fail reports an invocation error before any byte of the answer was sent.
func (l Loop) fail(ctx context.Context, id string, f failure) error {
	r := f.report()
	body, _ := json.Marshal(r)
	return l.post(ctx, id, "/error", jsonType, body, http.Header{headerErrorType: {r.Type}})
}

// send posts the guard's answer as one streamed answer: the prelude, the separator, then the body as it is read. The
// two error trailers are declared up front and filled only when the stream fails.
func (l Loop) send(ctx, bounded context.Context, id string, resp *http.Response) error {
	reader, writer := io.Pipe()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.url(id+"/response"), reader)
	if err != nil {
		return fmt.Errorf("streaming the answer to invocation %s: %w", id, err)
	}
	req.Header.Set(headerMode, streaming)
	req.Header.Set("Content-Type", IntegrationType)
	req.Trailer = http.Header{headerErrorType: nil, headerErrorBody: nil}
	posted := make(chan error, 1)
	go func() { posted <- l.answered(req) }()
	if f := l.copyAnswer(bounded, writer, resp); f != 0 {
		r := f.report()
		body, _ := json.Marshal(r)
		req.Trailer.Set(headerErrorType, r.Type)
		req.Trailer.Set(headerErrorBody, base64.StdEncoding.EncodeToString(body))
	}
	_ = writer.Close()
	return <-posted
}

func (l Loop) answered(req *http.Request) error {
	resp, err := l.client().Do(req) //nolint:gosec // the Runtime API Lambda named, never an address a caller gave
	if err != nil {
		return fmt.Errorf("streaming an answer: %w", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		return fmt.Errorf("the Runtime API refused a streamed answer with status %d", resp.StatusCode)
	}
	return nil
}

// copyAnswer writes the prelude and the separator, then every piece of the guard's body as it arrives, and gives the
// failure the stream ended with, or 0 when it ended cleanly.
func (l Loop) copyAnswer(bounded context.Context, w io.Writer, resp *http.Response) failure {
	head, _ := json.Marshal(preludeOf(resp))
	if _, err := io.WriteString(w, string(head)+separator); err != nil {
		return errStreamBroken
	}
	piece := make([]byte, 32<<10)
	var sent int64
	for {
		n, err := resp.Body.Read(piece)
		if sent += int64(n); sent > l.maxStream() {
			return errSizeLimit
		}
		if _, werr := w.Write(piece[:n]); werr != nil {
			return errStreamBroken
		}
		switch {
		case errors.Is(err, io.EOF):
			return 0
		case err != nil && bounded.Err() != nil && ctxErrIsDeadline(bounded):
			return errTimeLimit
		case err != nil:
			return errStreamBroken
		}
	}
}

func ctxErrIsDeadline(ctx context.Context) bool {
	return errors.Is(ctx.Err(), context.DeadlineExceeded)
}

// preludeOf gives the caller the guard's status and headers, with Set-Cookie moved to the cookies and the headers
// that belong to the guard's own connection left out.
func preludeOf(resp *http.Response) prelude {
	p := prelude{StatusCode: resp.StatusCode, Headers: map[string]string{}, Cookies: resp.Header.Values("Set-Cookie")}
	for name, values := range resp.Header {
		if name == "Set-Cookie" || !forwarded(name) {
			continue
		}
		p.Headers[name] = strings.Join(values, ", ")
	}
	if p.Cookies == nil {
		p.Cookies = []string{}
	}
	return p
}
