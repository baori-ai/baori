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

// New returns a client for the worker at a base URL.
func New(base string) *Client {
	return &Client{base: base, http: &http.Client{Timeout: callTimeout}}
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

func (c *Client) post(ctx context.Context, path string, body, into any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encoding the request to %s: %w", path, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(data))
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
	return c.decode(path, resp.StatusCode, answer, into)
}

func (c *Client) decode(path string, status int, answer []byte, into any) error {
	var head struct {
		Error *wire.CallError `json:"error"`
	}
	notJSON := json.Unmarshal(answer, &head)
	if notJSON == nil && head.Error != nil {
		return head.Error
	}
	if status >= http.StatusInternalServerError {
		return fmt.Errorf("worker at %s answered %d on %s: %w", c.base, status, path, wire.ErrNoAnswer)
	}
	if status >= http.StatusBadRequest {
		return &wire.CallError{Message: fmt.Sprintf("worker at %s answered %d on %s", c.base, status, path)}
	}
	if notJSON != nil {
		return fmt.Errorf("worker at %s answered %s with something that is not JSON: %w", c.base, path, wire.ErrNoAnswer)
	}
	if err := json.Unmarshal(answer, into); err != nil {
		return fmt.Errorf("worker at %s answered %s in the wrong shape (%w): %w", c.base, path, err, wire.ErrNoAnswer)
	}
	return nil
}

func (c *Client) unreachable(err error) error {
	return fmt.Errorf("worker at %s: %w: %w: %w", c.base, wire.ErrUnreachable, wire.ErrNoAnswer, err)
}

func closeBody(resp *http.Response) {
	_ = resp.Body.Close()
}
