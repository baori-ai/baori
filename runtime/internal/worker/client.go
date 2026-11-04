// Package worker is the HTTP client of the TypeScript worker.
package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

const (
	callTimeout   = 30 * time.Second
	maxAnswerSize = 16 << 20
)

// Client calls one worker. Every call has a timeout and ends with its context.
type Client struct {
	base string
	http *http.Client
}

// New returns a client for the worker at a base URL. It follows no redirect: only that address may hear a request.
func New(base string) *Client {
	return &Client{base: base, http: &http.Client{Timeout: callTimeout, CheckRedirect: followNoRedirect}}
}

func followNoRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

// Health asks the worker whether it is up.
func (c *Client) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/health", http.NoBody)
	if err != nil {
		return fmt.Errorf("worker address %s: %w", c.base, err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return c.unreachable(err)
	}
	defer closeBody(resp)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("worker at %s answered %d on /health", c.base, resp.StatusCode)
	}
	return nil
}

// call is one request: where it goes, what it sends and where its answer lands.
type call struct {
	path string
	body any
	into any
}

func (c *Client) post(ctx context.Context, sent call) error {
	data, err := json.Marshal(sent.body)
	if err != nil {
		return fmt.Errorf("encoding the request to %s: %w", sent.path, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+sent.path, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("worker address %s: %w", c.base, err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return c.unreachable(err)
	}
	defer closeBody(resp)
	answer, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerSize))
	if err != nil {
		return c.unreachable(err)
	}
	return c.decode(sent, resp.StatusCode, answer)
}

func (c *Client) decode(sent call, status int, answer []byte) error {
	if isRedirect(status) {
		return fmt.Errorf("worker at %s answered %d on %s: %w", c.base, status, sent.path, wire.ErrNoAnswer)
	}
	head, stated, notJSON := readHead(answer)
	if key := caseVariant(head, sent.into); key != "" {
		return fmt.Errorf(
			"worker at %s answered %s with %s, which differs only by case from a field: %w",
			c.base, sent.path, key, wire.ErrNoAnswer,
		)
	}
	if stated != nil {
		return stated
	}
	if status >= http.StatusInternalServerError {
		return fmt.Errorf("worker at %s answered %d on %s: %w", c.base, status, sent.path, wire.ErrNoAnswer)
	}
	if status >= http.StatusBadRequest {
		return &wire.CallError{Message: fmt.Sprintf("worker at %s answered %d on %s", c.base, status, sent.path)}
	}
	if notJSON != nil {
		return fmt.Errorf("worker at %s answered %s with something that is not JSON: %w", c.base, sent.path, wire.ErrNoAnswer)
	}
	if head == nil {
		return fmt.Errorf("worker at %s answered %s with null: %w", c.base, sent.path, wire.ErrNoAnswer)
	}
	if err := json.Unmarshal(answer, sent.into); err != nil {
		return fmt.Errorf("worker at %s answered %s in the wrong shape (%w): %w", c.base, sent.path, err, wire.ErrNoAnswer)
	}
	return nil
}

// isRedirect tells a 3xx. Whatever its body says, it is no answer from the worker, so it is read as no usable answer
// ahead of any stated failure or field in it.
func isRedirect(status int) bool {
	return status >= http.StatusMultipleChoices && status < http.StatusBadRequest
}

// readHead reads an answer's keys and its stated failure. The failure comes from the last error key alone, as
// JSON.parse reads it: decoding the whole answer into a struct would merge the fields of a same-key duplicate.
func readHead(answer []byte) (map[string]json.RawMessage, *wire.CallError, error) {
	var head map[string]json.RawMessage
	if err := json.Unmarshal(answer, &head); err != nil {
		return nil, nil, err
	}
	var stated *wire.CallError
	if raw, found := head[errorKey]; found {
		if err := json.Unmarshal(raw, &stated); err != nil {
			return nil, nil, err
		}
	}
	return head, stated, nil
}

func (c *Client) unreachable(err error) error {
	return fmt.Errorf("worker at %s: %w: %w: %w", c.base, wire.ErrUnreachable, wire.ErrNoAnswer, err)
}

func closeBody(resp *http.Response) {
	_ = resp.Body.Close()
}
