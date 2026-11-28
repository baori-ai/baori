package workertest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// RawAnswer makes the HTTP handler answer with this status and body instead of a message.
type RawAnswer struct {
	Status int
	Body   string
}

// Error names the raw answer.
func (a *RawAnswer) Error() string {
	return "raw answer: " + a.Body
}

// Handler serves the stub over HTTP, the way the real worker answers. A script that returns wire.ErrNoAnswer has its
// connection dropped, and one that returns a RawAnswer has it written as it is.
func (s *Stub) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+EndpointMap, serve(s.Map))
	mux.HandleFunc("POST "+EndpointExecute, serve(s.Execute))
	mux.HandleFunc("POST "+EndpointCondition, serve(s.Condition))
	mux.HandleFunc("POST "+EndpointOutput, serve(s.Output))
	mux.HandleFunc("POST "+EndpointFake, serve(s.Fake))
	mux.HandleFunc("POST "+EndpointReconcile, serve(s.Reconcile))
	mux.HandleFunc("POST "+EndpointCheck, serve(s.Check))
	mux.HandleFunc("POST "+EndpointReport, serve(s.Report))
	mux.HandleFunc("POST "+EndpointHold, serve(s.Hold))
	mux.HandleFunc("POST "+EndpointDrop, serve(s.Drop))
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	return s.counting(mux)
}

func serve[Req, Resp any](call func(context.Context, Req) (Resp, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req Req
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		resp, err := call(r.Context(), req)
		if err != nil {
			writeFailure(w, err)
			return
		}
		writeJSON(w, resp)
	}
}

func writeFailure(w http.ResponseWriter, err error) {
	if errors.Is(err, wire.ErrContextUnknown) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"contextUnknown":true}`))
		return
	}
	var raw *RawAnswer
	if errors.As(err, &raw) {
		w.WriteHeader(raw.Status)
		_, _ = w.Write([]byte(raw.Body))
		return
	}
	var call *wire.CallError
	if errors.As(err, &call) {
		writeJSON(w, map[string]any{"error": call})
		return
	}
	dropConnection(w)
}

func dropConnection(w http.ResponseWriter) {
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	conn, _, err := hijacker.Hijack()
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	_ = conn.Close()
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
