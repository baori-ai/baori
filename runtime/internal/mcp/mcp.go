// Package mcp is a thin MCP adapter over the guard's own front door: JSON-RPC 2.0 over POST /mcp, answering plain
// JSON, protocol version 2025-06-18, or 2025-11-25 with tasks for a client that asks for it. It lists and starts
// agents only through the Backend it is given, so the key check, the route and the rate limit are the same as for
// http. Standard library only.
package mcp

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

// ProtocolVersion is the MCP version this guard speaks.
const ProtocolVersion = "2025-06-18"

const maxBody = 1 << 20

// The JSON-RPC error codes the adapter answers with.
const (
	codeParse   = -32700
	codeInvalid = -32600
	codeMethod  = -32601
	codeParams  = -32602
)

// Tool is one agent as tools/list shows it.
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Execution   *Execution      `json:"execution,omitempty"`
}

// Backend is what the guard lends the adapter. Each call writes its own refusal and says false when it refused.
// Finish, when set, gives what a started call answers: the run id, and its output when the caller waited for it. Asked
// by a task status read (Probing), it also gives when the run was created and last moved on, under KeyCreatedAt and
// KeyLastUpdatedAt.
type Backend struct {
	List   func(w http.ResponseWriter, r *http.Request) ([]Tool, bool)
	Start  func(w http.ResponseWriter, r *http.Request, name string, input any) (string, bool)
	Finish func(r *http.Request, runID string) any
	// Now is the time a task's ttl is held to; nil is the machine's.
	Now func() time.Time
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func write(w http.ResponseWriter, id json.RawMessage, result any, failure *rpcError) {
	if id == nil {
		id = json.RawMessage("null")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(response{JSONRPC: "2.0", ID: id, Result: result, Error: failure})
}

func fail(w http.ResponseWriter, id json.RawMessage, code int, message string) {
	write(w, id, nil, &rpcError{Code: code, Message: message})
}

// Handler serves POST /mcp.
func Handler(backend Backend, version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			fail(w, nil, codeParse, "the request body could not be read")
			return
		}
		var req request
		if err := json.NewDecoder(bytes.NewReader(data)).Decode(&req); err != nil {
			fail(w, nil, codeParse, "the request is not JSON-RPC 2.0")
			return
		}
		if req.JSONRPC != "2.0" || req.Method == "" {
			fail(w, req.ID, codeInvalid, "the request is not JSON-RPC 2.0")
			return
		}
		dispatch(w, r, call{req: req, backend: backend, version: version})
	}
}
