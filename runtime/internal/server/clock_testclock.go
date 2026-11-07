//go:build testclock

package server

import (
	"net/http"
	"time"
)

// settable is a clock a test may move.
type settable interface {
	Set(at time.Time)
}

type clockRequest struct {
	Now time.Time `json:"now"`
}

// testRoutes adds POST /api/clock, in a guard built with the testclock tag only, from this machine only.
func (s *Server) testRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/clock", func(w http.ResponseWriter, r *http.Request) {
		clock, ok := s.options.Clock.(settable)
		if !ok || !fromLoopback(r) {
			s.noRoute(w, r)
			return
		}
		var req clockRequest
		if !decodeBody(w, r, &req) {
			return
		}
		clock.Set(req.Now)
		writeJSON(w, http.StatusOK, map[string]time.Time{"now": req.Now})
	})
}
