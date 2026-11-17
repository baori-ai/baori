package mcp

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

type call struct {
	req     request
	backend Backend
	version string
}

func dispatch(w http.ResponseWriter, r *http.Request, c call) {
	if strings.HasPrefix(c.req.Method, "notifications/") {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	switch c.req.Method {
	case "initialize":
		write(w, c.req.ID, map[string]any{
			"protocolVersion": ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]string{"name": "baori-guard", "version": c.version},
		}, nil)
	case "ping":
		write(w, c.req.ID, map[string]any{}, nil)
	case "tools/list":
		list(w, r, c)
	case "tools/call":
		start(w, r, c)
	default:
		fail(w, c.req.ID, codeMethod, "this guard has no method "+c.req.Method)
	}
}

func list(w http.ResponseWriter, r *http.Request, c call) {
	tools, ok := c.backend.List(w, r)
	if !ok {
		return
	}
	if tools == nil {
		tools = []Tool{}
	}
	write(w, c.req.ID, map[string]any{"tools": tools}, nil)
}

type callParams struct {
	Name      string `json:"name"`
	Arguments any    `json:"arguments"`
}

func start(w http.ResponseWriter, r *http.Request, c call) {
	var params callParams
	if err := json.Unmarshal(c.req.Params, &params); err != nil || params.Name == "" {
		fail(w, c.req.ID, codeParams, "tools/call names a tool and gives its arguments")
		return
	}
	input := params.Arguments
	if input == nil {
		input = map[string]any{}
	}
	runID, ok := c.backend.Start(w, r, params.Name, input)
	if !ok {
		return
	}
	text := `{"runId":` + strconv.Quote(runID) + `}`
	if c.backend.Finish != nil {
		if answer, err := json.Marshal(c.backend.Finish(r, runID)); err == nil {
			text = string(answer)
		}
	}
	write(w, c.req.ID, map[string]any{
		"content": []map[string]string{{"type": "text", "text": text}},
		"isError": false,
	}, nil)
}
