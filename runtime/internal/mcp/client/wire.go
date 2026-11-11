package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/mcp"
)

const (
	rpcVersion       = "2.0"
	methodInitialize = "initialize"
	methodList       = "tools/list"
	methodCall       = "tools/call"
	headerSession    = "Mcp-Session-Id"
	headerProtocol   = "Mcp-Protocol-Version"
	codeMethod       = -32601
	codeParams       = -32602
)

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type outgoing struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  any             `json:"params,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type incoming struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *rpcError       `json:"error,omitempty"`
}

// session is one initialized conversation with the server: its session id, once given, and the next request id.
type session struct {
	client *Client
	id     string
	ready  bool
	next   int
}

func (s *session) post(ctx context.Context, message outgoing) (*http.Response, error) {
	body, err := json.Marshal(message)
	if err != nil {
		return nil, fmt.Errorf("%w: the request cannot be written as JSON", ErrProtocol)
	}
	options := s.client.options
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, options.URL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: its address cannot be read", ErrUnreachable)
	}
	for name, value := range options.Headers {
		request.Header.Set(name, value)
	}
	if options.Token != "" {
		request.Header.Set("Authorization", "Bearer "+options.Token)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if s.id != "" {
		request.Header.Set(headerSession, s.id)
	}
	if s.ready {
		request.Header.Set(headerProtocol, mcp.ProtocolVersion)
	}
	response, err := s.client.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	return response, nil
}

func statusProblem(status int) error {
	switch {
	case status >= http.StatusMultipleChoices && status < http.StatusBadRequest:
		return ErrRedirect
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return fmt.Errorf("%w: it answered with status %d", ErrRefused, status)
	case status < http.StatusOK || status >= http.StatusMultipleChoices:
		return fmt.Errorf("%w: it answered with status %d", ErrProtocol, status)
	}
	return nil
}

// request sends one call and reads its answer, refusing any request the server sends back meanwhile.
func (s *session) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	s.next++
	id := strconv.Itoa(s.next)
	response, err := s.post(ctx, outgoing{JSONRPC: rpcVersion, ID: json.RawMessage(id), Method: method, Params: params})
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if err := statusProblem(response.StatusCode); err != nil {
		return nil, err
	}
	if given := response.Header.Get(headerSession); given != "" && s.id == "" {
		s.id = given
	}
	return s.answer(ctx, response, id)
}

// notify sends one message that takes no answer.
func (s *session) notify(ctx context.Context, message outgoing) error {
	response, err := s.post(ctx, message)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	return statusProblem(response.StatusCode)
}

type initialized struct {
	ProtocolVersion string `json:"protocolVersion"`
}

// open starts a session: initialize, the version check, then the initialized notification.
func (c *Client) open(ctx context.Context) (*session, error) {
	s := &session{client: c}
	params := map[string]any{
		"protocolVersion": mcp.ProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "baori-guard", "version": "1"},
	}
	raw, err := s.request(ctx, methodInitialize, params)
	if err != nil {
		return nil, err
	}
	var result initialized
	if err := json.Unmarshal(raw, &result); err != nil || result.ProtocolVersion == "" {
		return nil, fmt.Errorf("%w: its initialize answer states no version", ErrProtocol)
	}
	if result.ProtocolVersion != mcp.ProtocolVersion {
		return nil, fmt.Errorf("%w: it offers %q and this guard speaks %s", ErrVersion,
			result.ProtocolVersion, mcp.ProtocolVersion)
	}
	s.ready = true
	if err := s.notify(ctx, outgoing{JSONRPC: rpcVersion, Method: "notifications/initialized"}); err != nil {
		return nil, err
	}
	return s, nil
}
