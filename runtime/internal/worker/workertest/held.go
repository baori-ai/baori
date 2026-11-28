package workertest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// The endpoints of a held context.
const (
	EndpointHold = "/context"
	EndpointDrop = "/context/drop"
)

// held is the contexts the stub holds, by run and then by digest, like the real worker.
type held map[string]map[string]map[string]any

// Hold keeps a run's context for the calls that name its digest, when the digest is the one of the text it got.
func (s *Stub) Hold(_ context.Context, req wire.HoldRequest) (wire.HoldResponse, error) {
	sum := sha256.Sum256([]byte(req.Text))
	if hex.EncodeToString(sum[:]) != req.Digest {
		return wire.HoldResponse{}, &wire.CallError{Message: "the context text does not match its digest"}
	}
	var values map[string]any
	if err := json.Unmarshal([]byte(req.Text), &values); err != nil {
		return wire.HoldResponse{}, &wire.CallError{Message: "the context text is not a JSON object"}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.holds++
	if s.held == nil {
		s.held = held{}
	}
	if s.held[req.Run] == nil {
		s.held[req.Run] = map[string]map[string]any{}
	}
	s.held[req.Run][req.Digest] = values
	return wire.HoldResponse{Held: true}, nil
}

// Drop forgets every context the stub holds for a run.
func (s *Stub) Drop(_ context.Context, req wire.DropRequest) (wire.DropResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.held, req.Run)
	return wire.DropResponse{}, nil
}

// Forget drops every context the stub holds, as a worker that restarted would.
func (s *Stub) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.held = nil
}

// Holds counts the contexts the stub was given, and Unknown the calls that named one it did not hold.
func (s *Stub) Holds() (holds, unknown int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.holds, s.unknown
}

// HeldRuns counts the runs the stub holds any context for.
func (s *Stub) HeldRuns() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.held)
}

// joined gives a call's full context: the held one it names with what the call carries laid over it. A call naming
// no held context keeps its own.
func (s *Stub) joined(named *wire.HeldContext, own map[string]any) (map[string]any, map[string]any, error) {
	if named == nil {
		return own, nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	base, found := s.held[named.Run][named.Digest]
	if !found {
		s.unknown++
		return nil, nil, fmt.Errorf("the stub holds no context %s for run %s: %w",
			named.Digest, named.Run, wire.ErrContextUnknown)
	}
	joined := maps.Clone(base)
	maps.Copy(joined, own)
	return joined, base, nil
}

// fullRaw gives a recorded call's request as JSON with the held context laid in, as if the call had carried it.
func fullRaw(slim json.RawMessage, base map[string]any) json.RawMessage {
	var request map[string]any
	if json.Unmarshal(slim, &request) != nil {
		return slim
	}
	own, _ := request["context"].(map[string]any)
	joined := maps.Clone(base)
	maps.Copy(joined, own)
	request["context"] = joined
	delete(request, "held")
	full, err := json.Marshal(request)
	if err != nil {
		return slim
	}
	return full
}

// Received counts the request bytes the stub was sent over HTTP.
func (s *Stub) Received() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.received
}

// counting adds every request body's size to what the stub received.
func (s *Stub) counting(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = &countedBody{ReadCloser: r.Body, stub: s}
		next.ServeHTTP(w, r)
	})
}

// countedBody counts what is read of a request body.
type countedBody struct {
	io.ReadCloser
	stub *Stub
}

func (b *countedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.stub.mu.Lock()
	b.stub.received += int64(n)
	b.stub.mu.Unlock()
	return n, err
}
