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
		version := negotiated(c.req.Params)
		write(w, c.req.ID, map[string]any{
			"protocolVersion": version,
			"capabilities":    capabilities(version),
			"serverInfo":      map[string]string{"name": "baori-guard", "version": c.version},
		}, nil)
	case "ping":
		write(w, c.req.ID, map[string]any{}, nil)
	case "tools/list":
		list(w, r, c)
	case "tools/call":
		start(w, r, c)
	case "tasks/get":
		getTask(w, r, c)
	case "tasks/result":
		taskResult(w, r, c)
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
	for i := range tools {
		tools[i].Execution = &Execution{TaskSupport: "optional"}
	}
	write(w, c.req.ID, map[string]any{keyTools: tools}, nil)
}

type callParams struct {
	Name      string          `json:"name"`
	Arguments any             `json:"arguments"`
	Task      json.RawMessage `json:"task"`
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
	if len(params.Task) > 0 {
		answer, _ := standing(r, c, runID)
		status, _ := answer["status"].(string)
		write(w, c.req.ID, map[string]any{"task": newTask(runID, status)}, nil)
		return
	}
	text := `{"runId":` + strconv.Quote(runID) + `}`
	if c.backend.Finish != nil {
		if answer, err := json.Marshal(c.backend.Finish(r, runID)); err == nil {
			text = string(answer)
		}
	}
	text = followed(text, runID)
	write(w, c.req.ID, toolResult(text, false), nil)
}
