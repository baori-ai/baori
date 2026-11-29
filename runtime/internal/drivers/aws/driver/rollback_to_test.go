package driver_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

func deployedTwice(t *testing.T) (*fakeAWS, *harness, drivers.EnvironmentRef) {
	t.Helper()
	fake, h, ref := deployed(t)
	drivertest.Deploy(t, h.setup(t, h.trusted, company), ref, 2)
	return fake, h, ref
}

func TestAC30RollbackToPointsTheAliasAtTheKeptVersionHoldingTheDigest(t *testing.T) {
	fake, h, ref := deployedTwice(t)
	got, err := h.driver.RollbackTo(context.Background(), ref, drivertest.Digest(1))
	if err != nil || got.Digest != drivertest.Digest(1) {
		t.Fatalf("AC-30 a rollback to a kept digest gave %+v, %v", got, err)
	}
	if now, _ := h.driver.Current(context.Background(), ref); now != drivertest.Digest(1) {
		t.Errorf("AC-30 the alias points at %q, want the kept digest", now)
	}
	if len(fake.functions[ref.ID].versions) < 2 {
		t.Errorf("AC-30 a rollback deleted a version: %v", fake.functions[ref.ID].versions)
	}
}

func TestAC30ARerunOfRollbackToChangesNothingTheSecondTime(t *testing.T) {
	_, h, ref := deployedTwice(t)
	if _, err := h.driver.RollbackTo(context.Background(), ref, drivertest.Digest(1)); err != nil {
		t.Fatal(err)
	}
	_, before := h.recorder.count(sent.change)
	again, err := h.driver.RollbackTo(context.Background(), ref, drivertest.Digest(1))
	_, after := h.recorder.count(sent.change)
	if err != nil || again.Digest != drivertest.Digest(1) || after != before {
		t.Errorf("AC-30 a rerun gave %+v, %v and made %d changes", again, err, after-before)
	}
}

func TestAC30RollbackToADigestNoVersionHoldsIsRefusedNamingTheRecovery(t *testing.T) {
	_, h, ref := deployedTwice(t)
	for _, digest := range []string{drivertest.Digest(9), ""} {
		_, err := h.driver.RollbackTo(context.Background(), ref, digest)
		if !errors.Is(err, driver.ErrNotHeld) || !strings.Contains(err.Error(), "redeploy the earlier commit") {
			t.Errorf("AC-30 a rollback to %q gave %v", digest, err)
		}
	}
	if _, err := h.driver.Rollback(context.Background(), ref); !errors.Is(err, driver.ErrNothingKept) ||
		!strings.Contains(err.Error(), driver.Recovery) {
		t.Errorf("AC-30 nothing kept did not name the recovery: %v", err)
	}
}

func TestAC30RollbackToRefusedReadsAndUnknownEnvironmentsStopBeforeAnyChange(t *testing.T) {
	fake, h, ref := deployedTwice(t)
	foreign := drivers.EnvironmentRef{Location: ref.Location, ID: "someone-else"}
	if _, err := h.driver.RollbackTo(context.Background(), foreign, drivertest.Digest(1)); err == nil {
		t.Error("AC-30 a foreign environment was rolled back")
	}
	fake.answers["GET 2015-03-31 functions versions"] = []int{http.StatusForbidden, http.StatusForbidden}
	if _, err := h.driver.RollbackTo(context.Background(), ref, drivertest.Digest(1)); err == nil {
		t.Error("AC-30 a refused versions read let the rollback through")
	}
	fake.answers["GET 2015-03-31 functions aliases"] = []int{http.StatusForbidden}
	if _, err := h.driver.RollbackTo(context.Background(), ref, drivertest.Digest(1)); err == nil {
		t.Error("AC-30 a refused alias read let the rollback through")
	}
}
