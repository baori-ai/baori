//go:build testclock

package server_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/server"
)

func TestAGuardBuiltForTestsMovesItsClockFromThisMachine(t *testing.T) {
	clock := scheduler.NewManualClock(time.Date(2026, 11, 7, 5, 59, 0, 0, time.UTC))
	s := newSiteWith(t, func(options *server.Options) { options.Clock = clock })
	s.expectStatus(http.MethodPost, "/api/clock", `{"now":"2026-11-07T06:00:00Z"}`, http.StatusOK)
	if clock.Now().Sub(time.Date(2026, 11, 7, 6, 0, 0, 0, time.UTC)) > time.Minute {
		t.Errorf("got %v", clock.Now())
	}
	plain := newSite(t)
	plain.expectStatus(http.MethodPost, "/api/clock", `{"now":"2026-11-07T06:00:00Z"}`, http.StatusNotFound)
}
