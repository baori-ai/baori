package rds_test

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/rds"
)

const (
	least    = "ServerlessV2ScalingConfiguration.MinCapacity"
	most     = "ServerlessV2ScalingConfiguration.MaxCapacity"
	idle     = "ServerlessV2ScalingConfiguration.SecondsUntilAutoPause"
	modify   = "ModifyDBCluster"
	restedID = "baori-run-rest"
)

// noted keeps the call and gives its action and cluster. It takes a ModifyDBCluster into the cluster as RDS does: a
// value not named stays as it is, and a cluster that is not there is refused.
func (f *fakeRDS) noted(w http.ResponseWriter, form url.Values) (string, string, bool) {
	action, id := form.Get("Action"), form.Get("DBClusterIdentifier")
	f.calls = append(f.calls, action)
	if action != modify {
		return action, id, true
	}
	held, there := f.clusters[id]
	if !there {
		fault(w, http.StatusNotFound, "DBClusterNotFoundFault")
		return action, id, false
	}
	for _, field := range []string{least, most, idle} {
		if form.Has(field) {
			held.Set(field, form.Get(field))
		}
	}
	return action, id, true
}

// @obligation AC-93
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC93EachSleepModeReadsBackAsZeroWithThePauseOrHalfAUnit(t *testing.T) {
	fake, client := newRDS(t)
	if err := client.Ensure(t.Context(), rds.Cluster{ID: restedID, Writer: restedID + "-writer"}); err != nil {
		t.Fatal(err)
	}
	fake.clusters[restedID].Set(most, "8")
	for _, want := range []struct{ mode, least, idle string }{
		{drivers.SleepStayAwake, "0.5", "300"},
		{drivers.SleepPause, "0", "300"},
	} {
		fake.clusters[restedID].Set(idle, "300")
		if want.mode == drivers.SleepPause {
			fake.clusters[restedID].Set(idle, "900")
		}
		if err := client.Rest(t.Context(), restedID, want.mode); err != nil {
			t.Fatalf("AC-93 %s: %v", want.mode, err)
		}
		held := fake.clusters[restedID]
		if held.Get(least) != want.least || held.Get(idle) != want.idle || held.Get(most) != "8" {
			t.Errorf("AC-93 after %s the cluster reads %s units, %s seconds and at most %s, want %s, %s and 8",
				want.mode, held.Get(least), held.Get(idle), held.Get(most), want.least, want.idle)
		}
	}
	if err := client.Rest(t.Context(), restedID, "off"); !errors.Is(err, rds.ErrMode) {
		t.Errorf("AC-93 a mode that is none gave %v", err)
	}
	sent := slices.DeleteFunc(slices.Clone(fake.calls), func(action string) bool { return action != modify })
	if len(sent) != 2 {
		t.Errorf("AC-93 the two modes sent %d changes: %v", len(sent), fake.calls)
	}
	if err := client.Rest(t.Context(), "baori-run-none", drivers.SleepPause); err == nil {
		t.Error("AC-93 a cluster that is not there was set")
	}
}
