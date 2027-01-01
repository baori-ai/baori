package driver_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// A deploy and a rollback each make the first call of the version they put live, once and without waiting for it, so a
// project that has only schedules starts by itself. The connector gets none.
//
// @obligation AC-11
func TestAC11ADeployAndARollbackMakeTheFirstCallOfTheLiveVersion(t *testing.T) {
	fake, h, ref := deployed(t)
	var got []string
	fake.invoked = func(payload []byte) (int, any) {
		got = append(got, string(payload))
		return http.StatusAccepted, map[string]any{}
	}
	setup := h.setup(t, h.trusted, company)
	drivertest.Deploy(t, setup, ref, 2)
	if _, err := h.driver.RollbackTo(t.Context(), ref, drivertest.Digest(1)); err != nil {
		t.Fatal(err)
	}
	pings := slices.DeleteFunc(slices.Clone(got), func(one string) bool { return one != lambdart.PingEvent })
	if len(pings) != 2 {
		t.Fatalf("AC-11 a deploy and a rollback sent %v, want one first call each", got)
	}
}

// A first call AWS does not take, or a guard that is not ready as its run database is paused, fails no deploy.
//
// @obligation AC-11
func TestAC11AFirstCallThatFailsLeavesTheDeployDone(t *testing.T) {
	fake, h, ref := deployed(t)
	fake.invoked = func([]byte) (int, any) { return http.StatusForbidden, errorCode("AccessDeniedException") }
	drivertest.Deploy(t, h.setup(t, h.trusted, company), ref, 2)
	if now, err := h.driver.Current(t.Context(), ref); err != nil || now != drivertest.Digest(2) {
		t.Fatalf("AC-11 the live release is %q, %v", now, err)
	}
}
