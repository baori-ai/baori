package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
)

// ErrNotFound is a 404 from the Docker Engine API: the container, image, network or volume is not there.
var ErrNotFound = errors.New("engine: not found")

// maxMessage bounds how much of an error answer the client reads.
const maxMessage = 64 << 10

// Client is the server builder's Docker Engine API client: networks, volumes, sandboxed containers with a runtime
// and quotas, archives in and out, and image builds from a tar context. It names the same pinned API version as the
// container engine and holds no image or command of its own; the builder decides what it creates.
type Client struct {
	http *http.Client
}

// Dial returns a client over the Docker Engine API unix socket. A call ends with its context: a build waits as long
// as its own time limit, never a fixed client timeout.
func Dial(socket string) *Client {
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}
	return Over(&http.Transport{DialContext: dial})
}

// Over returns a client that sends every call through transport, which is how tests reach a stand-in engine.
func Over(transport http.RoundTripper) *Client {
	return &Client{http: &http.Client{Transport: transport}}
}

// APIError is an answer of the Docker Engine API outside 2xx: the call, the status and the engine's message.
type APIError struct {
	Call    string
	Status  int
	Message string
}

// Error names the call, the status and the engine's message.
func (e *APIError) Error() string {
	return fmt.Sprintf("engine: %s answered %d: %s", e.Call, e.Status, e.Message)
}

// Is makes a 404 an ErrNotFound.
func (e *APIError) Is(target error) bool {
	return target == ErrNotFound && e.Status == http.StatusNotFound
}

// request is one call: its method, path under the pinned version, body and content type.
type request struct {
	method string
	path   string
	body   io.Reader
	kind   string
	auth   string
}

// send makes one call and hands back the answer when it is 2xx; any other status is an APIError with the engine's
// message, and the body is closed.
func (c *Client) send(ctx context.Context, call request) (*http.Response, error) {
	body := call.body
	if body == nil {
		body = http.NoBody
	}
	asked, err := http.NewRequestWithContext(ctx, call.method, apiPrefix+call.path, body)
	if err != nil {
		return nil, err
	}
	if call.kind != "" {
		asked.Header.Set("Content-Type", call.kind)
	}
	if call.auth != "" {
		asked.Header.Set("X-Registry-Auth", call.auth)
	}
	answer, err := c.http.Do(asked)
	if err != nil {
		return nil, fmt.Errorf("engine: %s %s did not reach the Docker socket: %w", call.method, call.path, err)
	}
	if answer.StatusCode < http.StatusMultipleChoices {
		return answer, nil
	}
	defer func() { _ = answer.Body.Close() }()
	var said struct {
		Message string `json:"message"`
	}
	_ = json.NewDecoder(io.LimitReader(answer.Body, maxMessage)).Decode(&said)
	return nil, &APIError{Call: call.method + " " + call.path, Status: answer.StatusCode, Message: said.Message}
}

// exchange sends in as JSON when it is not nil and decodes the answer into out when out is not nil.
func (c *Client) exchange(ctx context.Context, method, path string, in, out any) error {
	call := request{method: method, path: path}
	if in != nil {
		encoded, err := json.Marshal(in)
		if err != nil {
			return err
		}
		call.body, call.kind = bytes.NewReader(encoded), "application/json"
	}
	answer, err := c.send(ctx, call)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(answer.Body, maxMessage))
		return nil
	}
	if err := json.NewDecoder(answer.Body).Decode(out); err != nil {
		return fmt.Errorf("engine: %s %s answered JSON that does not read: %w", method, path, err)
	}
	return nil
}

// gone drops ErrNotFound, for removals of what may already be gone.
func gone(err error) error {
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}
