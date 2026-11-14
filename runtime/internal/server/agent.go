package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
)

// Reach is one connector tool a live run calls and the hosts its connection reaches, never a key.
type Reach struct {
	Tool  string   `json:"tool"`
	Hosts []string `json:"hosts"`
}

// agentDetail is one agent's line with its samples. The plan is added by hand so its bytes stay those of the file.
type agentDetail struct {
	Agent
	Samples []json.RawMessage `json:"samples"`
}

// agent answers one loaded plan exactly as the guard read it, its refusal when it has one, and its samples.
func (s *Server) agent(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("agent")
	entry, raw, ok := s.options.Plans.Entry(name)
	if !ok {
		s.writeError(w, r, fmt.Errorf("%w: %s", ErrUnknownAgent, name))
		return
	}
	body, err := json.Marshal(agentDetail{Agent: entry, Samples: s.samplesOf(name)})
	if err != nil {
		s.writeError(w, r, fmt.Errorf("encoding the agent %s: %w", name, err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(withPlan(body, raw))
}

// withPlan splices the file's bytes into the answer, untouched. A file that is not JSON is left out; its refusal says
// why.
func withPlan(body, raw []byte) []byte {
	if !json.Valid(raw) {
		return append(body, '\n')
	}
	trimmed := bytes.TrimSuffix(body, []byte("}"))
	return append(append(append(trimmed, []byte(`,"plan":`)...), raw...), '}', '\n')
}

// samplesOf reads the samples of a loaded agent. Only a name the guard loaded reaches here, and a file that is absent
// or does not hold a list gives none.
func (s *Server) samplesOf(agent string) []json.RawMessage {
	samples := []json.RawMessage{}
	if s.options.Samples == nil {
		return samples
	}
	data, err := fs.ReadFile(s.options.Samples, agent+".json")
	if err != nil || json.Unmarshal(data, &samples) != nil {
		return []json.RawMessage{}
	}
	return samples
}
