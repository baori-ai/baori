package azure_test

import (
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/azure"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

func deployN(n int) call3 {
	return func(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
		t.Helper()
		_, err := h.driver.Deploy(t.Context(), ref, h.signer.Image(t, "acme.azurecr.io/agent", drivertest.Digest(n)))
		return err
	}
}

func reattach(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
	t.Helper()
	_, err := h.driver.AttachEnvironment(t.Context(), ref.Location, h.setup(t).Environment)
	return err
}

func rollback(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
	t.Helper()
	h.pin(drivertest.Digest(1), true)
	_, err := h.driver.Rollback(t.Context(), ref)
	return err
}

func rollbackTo(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
	t.Helper()
	_, err := h.driver.RollbackTo(t.Context(), ref, drivertest.Digest(1))
	return err
}

func current(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
	t.Helper()
	_, err := h.driver.Current(t.Context(), ref)
	return err
}

func scale(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
	t.Helper()
	return h.driver.ApplyScaling(t.Context(), ref, drivers.Scaling{Lanes: 2})
}

func health(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
	t.Helper()
	_, err := h.driver.Health(t.Context(), ref)
	return err
}

func metrics(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
	t.Helper()
	_, err := h.driver.Metrics(t.Context(), ref)
	return err
}

func inventory(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
	t.Helper()
	_, err := h.driver.Inventory(t.Context(), ref.Location)
	return err
}

func emergency(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
	t.Helper()
	return h.driver.EmergencyStop(t.Context(), ref)
}

func wake(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
	t.Helper()
	return h.driver.Wake(t.Context(), ref)
}

func ensure(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
	t.Helper()
	jobs, _ := h.driver.Jobs(ref)
	return jobs.Ensure(t.Context(), jobrun.Job{Kind: jobrun.KindRun, Image: "i", Timeout: time.Minute})
}

func invoke(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
	t.Helper()
	jobs, _ := h.driver.Jobs(ref)
	return jobs.Invoke(t.Context(), wakes.Wake{Name: continueID})
}

func login(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
	t.Helper()
	_, err := h.driver.RegistryLogin(t.Context(), ref.Location)
	return err
}

func pushToken(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
	t.Helper()
	_, err := h.driver.RegistryPushToken(t.Context(), ref.Location, "acme/agent")
	return err
}

func remove(t *testing.T, h *harness, ref drivers.EnvironmentRef) error {
	t.Helper()
	removed, err := h.driver.Remove(t.Context(), ref)
	if err != nil && (!errors.Is(err, azure.ErrNotStopped) || len(removed.KeptData) != 2) {
		t.Errorf("got %+v %v, want the data kept and ErrNotStopped", removed, err)
	}
	return err
}
