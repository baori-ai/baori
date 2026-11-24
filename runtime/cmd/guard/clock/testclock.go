//go:build testclock

// Package clock gives the guard its clock: the system clock when shipped, one tests move when built for them.
package clock

import (
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/proxied"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// Guard is a clock POST /api/clock moves, in a guard built for tests.
func Guard() scheduler.Clock {
	return scheduler.NewManualClock(time.Now())
}

type settable interface {
	Set(at time.Time)
}

func loopback(r *http.Request) bool {
	address, err := netip.ParseAddrPort(r.RemoteAddr)
	return err == nil && address.Addr().Unmap().IsLoopback() && !proxied.Marked(r)
}

// localHost says the Host a request names is this machine, as the API's own check asks.
func localHost(host string) bool {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = strings.Trim(host, "[]")
	}
	address, err := netip.ParseAddr(name)
	return name == "localhost" || (err == nil && address.Unmap().IsLoopback())
}

// WithTestRoutes adds POST /api/clock in front of the API, from this machine, to a loopback Host and with the dev
// key only; anything else goes on to the API and its own checks.
func WithTestRoutes(clock scheduler.Clock, api http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		moving, ok := clock.(settable)
		keyed := r.Header.Get("Authorization") == "Bearer "+keys.DevKey
		if r.Method != http.MethodPost || r.URL.Path != "/api/clock" || !ok || !loopback(r) || !localHost(r.Host) || !keyed {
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
