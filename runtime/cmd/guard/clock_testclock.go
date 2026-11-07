//go:build testclock

package main

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"time"

	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// guardClock is a clock POST /api/clock moves, in a guard built for tests.
func guardClock() scheduler.Clock {
	return scheduler.NewManualClock(time.Now())
}

type settable interface {
	Set(at time.Time)
}

func loopback(r *http.Request) bool {
	address, err := netip.ParseAddrPort(r.RemoteAddr)
	return err == nil && address.Addr().Unmap().IsLoopback()
}

// withTestRoutes adds POST /api/clock in front of the API, from this machine and with the dev key only.
func withTestRoutes(clock scheduler.Clock, api http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		moving, ok := clock.(settable)
		keyed := r.Header.Get("Authorization") == "Bearer "+keys.DevKey
		if r.Method != http.MethodPost || r.URL.Path != "/api/clock" || !ok || !loopback(r) || !keyed {
			api.ServeHTTP(w, r)
			return
		}
		var req struct {
			Now time.Time `json:"now"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
			http.Error(w, `{"error":"the clock takes {\"now\": an RFC 3339 time}"}`, http.StatusBadRequest)
			return
		}
		moving.Set(req.Now)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]time.Time{"now": req.Now})
	})
}
