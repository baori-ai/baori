package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// swapLock keeps a plan and its worker one pair: a run starts on both or neither, and a swap changes both together.
type swapLock struct {
	mu sync.RWMutex
}

type reloadRequest struct {
	Worker  string            `json:"worker"`
	Digests map[string]string `json:"digests"`
}

// reload rereads the plans. With a worker named it is a swap, which baori dev asks for once that worker holds them.
func (s *Server) reload(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodySize))
	if err != nil {
		writeSentence(w, http.StatusBadRequest, fmt.Sprintf("the request body is over %d bytes", maxBodySize))
		return
	}
	if len(bytes.TrimSpace(data)) == 0 {
		s.reloadPlans(w, r)
		return
	}
	var req reloadRequest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeSentence(w, http.StatusBadRequest, "the request body does not match this endpoint: "+err.Error())
		return
	}
	s.swap(w, r, req)
}

// reloadPlans rereads the plans and the routes together. An entries file the guard cannot route from refuses the
// reload and keeps the plans and routes it had, so routes never point at a plan set from another build.
func (s *Server) reloadPlans(w http.ResponseWriter, r *http.Request) {
	table, err := s.readEntries()
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	s.pair.mu.Lock()
	err = s.options.Plans.Reload()
	if err == nil {
		s.options.Entries.Set(table)
	}
	s.pair.mu.Unlock()
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	s.agents(w, r)
}

func (s *Server) swap(w http.ResponseWriter, r *http.Request, req reloadRequest) {
	if !fromLoopback(r) {
		writeSentence(w, http.StatusForbidden, "a new worker is accepted from this machine only")
		return
	}
	if !loopbackWorker(req.Worker) {
		writeSentence(w, http.StatusBadRequest, "a new worker must have a loopback address, not "+req.Worker)
		return
	}
	entries, err := s.options.Plans.read()
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	if !maps.Equal(digestsOf(entries), req.Digests) {
		writeSentence(w, http.StatusConflict, swapRefusal(entries))
		return
	}
	table, err := s.readEntries()
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	s.pair.mu.Lock()
	s.options.Plans.replace(entries)
	s.options.Entries.Set(table)
	generation := s.options.Engine.AddWorker(req.Worker, s.options.NewWorker(req.Worker))
	s.pair.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"generation": generation})
}

// readEntries reads the routes a reload or a swap would bring in. A guard reachable from outside refuses an open
// route, since a proxy on this machine makes outside callers look local.
func (s *Server) readEntries() (*entries.Table, error) {
	table, err := s.options.Entries.Read()
	if err != nil {
		return nil, fmt.Errorf("reading the routes: %w", err)
	}
	if s.options.AllowRemote && table.Open() {
		return nil, fmt.Errorf("%w: this guard runs with --allow-remote, so it refuses an open route; "+
			"remove .public() and build again", entries.ErrInvalid)
	}
	return table, nil
}

// swapRefusal names a plan file the guard itself refuses, since no later try can clear that one.
func swapRefusal(entries map[string]planEntry) string {
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		if refused := entries[name].agent.Refused; refused != "" {
			return refused
		}
	}
	return "the plan files changed since this worker started on them, nothing changed"
}

func digestsOf(entries map[string]planEntry) map[string]string {
	digests := make(map[string]string, len(entries))
	for name, entry := range entries {
		digests[name] = entry.agent.Digest
	}
	return digests
}

func loopbackWorker(address string) bool {
	parsed, err := url.Parse(address)
	return err == nil && parsed.Scheme == "http" && parsed.Host != "" && loopbackHost(parsed.Host)
}

func (s *Server) workers(w http.ResponseWriter, r *http.Request) {
	statuses, err := s.options.Engine.Workers()
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workers": statuses})
}

// startPaired starts a run on the plan and the worker that belong together right now.
func (s *Server) startPaired(req startSpec) (string, error) {
	s.pair.mu.RLock()
	defer s.pair.mu.RUnlock()
	p, err := s.options.Plans.Lookup(req.Agent)
	if err != nil {
		return "", err
	}
	return s.startOn(p, req)
}

func (s *Server) startOn(p *plan.Plan, req startSpec) (string, error) {
	runID, err := s.options.Engine.Start(engine.StartRequest{
		Plan: p, Input: req.Input, ThreadID: req.ThreadID, Entry: req.entry, Actor: req.actor, Waiting: req.waiting,
		Deliver: req.deliver,
	})
	if errors.Is(err, engine.ErrInput) {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("starting a run of %s: %w", req.Agent, err)
	}
	return runID, nil
}
