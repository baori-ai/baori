package driver_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/pinwire"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// AC-106: a pulled release is marked in the environment's own run database, by a person alone, and with nothing live
// there is nothing to tell.
//
// @obligation AC-106
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC106APullIsMarkedInTheEnvironmentsOwnRunDatabase(t *testing.T) {
	stop := newStopRig(t, -1)
	r := limitRig{stopRig: stop, d: asked(t, stop, stop.harness)}
	if limit := r.deploys(t, 2); limit != nil {
		t.Fatal(limit)
	}
	digest := drivertest.Digest(101)
	for range 2 {
		if err := r.d.PullRelease(t.Context(), r.ref, digest, person()); err != nil {
			t.Fatal(err)
		}
	}
	pulled := pinwire.Pulled(r.kept.Store)
	if marked, err := pulled(t.Context(), digest); err != nil || !marked {
		t.Fatalf("the release is marked %v, %v", marked, err)
	}
	if marked, err := pulled(t.Context(), drivertest.Digest(102)); err != nil || marked {
		t.Fatalf("another release is marked %v, %v", marked, err)
	}
	if marked, err := pinwire.Pulled(nil)(t.Context(), digest); err != nil || marked {
		t.Fatalf("a store that is no SQL one marked %v, %v", marked, err)
	}
	egret := drivers.Asked{Kind: gateevent.SignerEgret, Key: "E-1", At: noon()}
	if err := r.d.PullRelease(t.Context(), r.ref, digest, egret); err == nil {
		t.Fatal("Egret pulled a release")
	}
	if err := r.d.PullRelease(t.Context(), drivers.EnvironmentRef{}, digest, person()); err == nil {
		t.Fatal("a pull with no environment was told")
	}
}
