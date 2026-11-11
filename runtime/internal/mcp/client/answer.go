package client

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
)

const refusal = "this client uses a server's tools only"

// answer reads the answer to one request, as a JSON body or as a server-sent event stream, never past MaxBody.
func (s *session) answer(ctx context.Context, response *http.Response, id string) (json.RawMessage, error) {
	body := io.LimitReader(response.Body, MaxBody+1)
	media, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if media == "text/event-stream" {
		return s.stream(ctx, body, id)
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return nil, fmt.Errorf("%w: its answer broke off", ErrProtocol)
	}
	if len(data) > MaxBody {
		return nil, ErrTooLarge
	}
	result, done, err := s.take(ctx, data, id)
	if err == nil && !done {
		return nil, fmt.Errorf("%w: it sent no answer to the call", ErrProtocol)
	}
	return result, err
}

// stream reads events until the one that answers the request. Other messages are notifications, which are passed
// over, or requests of the server, which are refused.
func (s *session) stream(ctx context.Context, body io.Reader, id string) (json.RawMessage, error) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), MaxBody+1)
	var data bytes.Buffer
	read := 0
	for scanner.Scan() {
		line := scanner.Text()
		read += len(line) + 1
		if read > MaxBody {
			return nil, ErrTooLarge
		}
		if text, found := strings.CutPrefix(line, "data:"); found {
			data.WriteString(strings.TrimPrefix(text, " "))
			continue
		}
		if line != "" || data.Len() == 0 {
			continue
		}
		result, done, err := s.take(ctx, data.Bytes(), id)
		if err != nil || done {
			return result, err
		}
		data.Reset()
	}
	if errors.Is(scanner.Err(), bufio.ErrTooLong) {
		return nil, ErrTooLarge
	}
	return nil, fmt.Errorf("%w: its answer broke off", ErrProtocol)
}

// take reads one message. It says done when the message answers the request.
func (s *session) take(ctx context.Context, data []byte, id string) (json.RawMessage, bool, error) {
	var message incoming
	if err := json.Unmarshal(data, &message); err != nil {
		return nil, false, fmt.Errorf("%w: its answer is not JSON", ErrProtocol)
	}
	if message.Method != "" {
		s.refuse(ctx, message)
		return nil, false, nil
	}
	if string(message.ID) != id {
		return nil, false, fmt.Errorf("%w: it answered another call", ErrProtocol)
	}
	if message.Error != nil {
		return nil, false, rpcProblem(message.Error.Code)
	}
	if message.Result == nil {
		return nil, false, fmt.Errorf("%w: its answer holds no result", ErrProtocol)
	}
	return message.Result, true, nil
}

func rpcProblem(code int) error {
	if code == codeParams || code == codeMethod {
		return fmt.Errorf("%w: it answered with the error code %d", ErrDrift, code)
	}
	return fmt.Errorf("%w: it answered with the error code %d", ErrProtocol, code)
}

// refuse answers a request the server sent back with an error and logs it. A notification takes no answer.
func (s *session) refuse(ctx context.Context, message incoming) {
	if message.ID == nil {
		return
	}
	logger := s.client.options.Logger
	attrs := []any{"connection", s.client.options.Connection, "method", message.Method, "outcome", "refused"}
	logger.WarnContext(ctx, "a request from the MCP server was refused", attrs...)
	failure := &rpcError{Code: codeMethod, Message: refusal}
	if err := s.notify(ctx, outgoing{JSONRPC: rpcVersion, ID: message.ID, Error: failure}); err != nil {
		logger.WarnContext(ctx, "the refusal did not reach the MCP server", attrs...)
	}
}
