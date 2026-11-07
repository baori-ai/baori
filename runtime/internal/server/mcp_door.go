package server

import (
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/mcp"
)

// guardVersion is what the MCP server says it is.
const guardVersion = "0.1.0"

func (s *Server) mcpHandler() http.HandlerFunc {
	return mcp.Handler(mcp.Backend{List: s.mcpTools, Start: s.mcpStart}, guardVersion)
}

// mcpCaller decides who lists or calls: a key that passes, or no key from this machine, which sees public routes.
func (s *Server) mcpCaller(w http.ResponseWriter, r *http.Request) (door.Verdict, bool) {
	call := s.callOf(r)
	if call.Bearer == "" && call.Loopback {
		return door.Verdict{}, true
	}
	verdict := s.options.Door.Identify(call)
	if !verdict.Passed() {
		s.refuse(w, r, verdict)
		return verdict, false
	}
	return verdict, true
}

func (s *Server) mayList(verdict door.Verdict, route entries.Route) bool {
	if verdict.Dev || verdict.Key.Name != "" {
		return verdict.MayRun(route)
	}
	return route.Public
}

// mcpTools lists exactly the agents routed mcp that the caller may run.
func (s *Server) mcpTools(w http.ResponseWriter, r *http.Request) ([]mcp.Tool, bool) {
	verdict, ok := s.mcpCaller(w, r)
	if !ok {
		return nil, false
	}
	var tools []mcp.Tool
	for _, route := range s.options.Entries.Table().OfKind(entries.KindMCP) {
		p, err := s.options.Plans.Lookup(route.Agent)
		if err != nil || !s.mayList(verdict, route) {
			continue
		}
		schema := p.Input
		if len(schema) == 0 {
			schema = []byte(`{"type":"object"}`)
		}
		tools = append(tools, mcp.Tool{Name: route.Agent, Description: p.Title, InputSchema: schema})
	}
	return tools, true
}

// mcpStart checks a call against the key's permission on the named agent, never trusting that it was listed.
func (s *Server) mcpStart(w http.ResponseWriter, r *http.Request, name string, input any) (string, bool) {
	if _, ok := s.mcpCaller(w, r); !ok {
		return "", false
	}
	route, routed := s.options.Entries.Table().MCP(name)
	if !routed {
		writeSentence(w, http.StatusNotFound, "there is no tool "+name+" on this guard")
		return "", false
	}
	verdict := s.options.Door.Admit(route, s.callOf(r))
	if !verdict.Passed() {
		s.refuse(w, r, verdict)
		return "", false
	}
	runID, err := s.startThrough(route, verdict.Actor, runRequest{Agent: name, Input: input})
	if err != nil {
		s.writeError(w, r, err)
		return "", false
	}
	return runID, true
}
