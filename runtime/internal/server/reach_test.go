package server_test

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
)

func refundReach() []server.Reach {
	return []server.Reach{{Tool: "create-refund", Hosts: []string{"api.stripe.com"}}}
}

func TestAC38ALiveListingCarriesTheToolsARunCallsAndTheirHosts(t *testing.T) {
	held := keys.NewStore(filepath.Join(t.TempDir(), "keys.json"))
	live := newSiteWith(t, func(o *server.Options) {
		o.Mode, o.ModelsLive, o.Reach = engine.ModeLive, true, refundReach()
		o.Door = &door.Door{Keys: held, Limiter: door.NewLimiter()}
	})
	answer := live.expectStatus(http.MethodGet, "/api/agents", "", http.StatusOK)
	want := `"reach":[{"tool":"create-refund","hosts":["api.stripe.com"]}]`
	expect(t, "the listing names the tool and its host", strings.Contains(answer, want), true)
}

func TestAC37AListingOffLiveModeCarriesNoReach(t *testing.T) {
	fakes := newSiteWith(t, func(o *server.Options) { o.ModelsLive, o.Reach = true, refundReach() })
	answer := fakes.expectStatus(http.MethodGet, "/api/agents", "", http.StatusOK)
	expect(t, "tools on fakes reach nothing", strings.Contains(answer, `"reach"`), false)
}
