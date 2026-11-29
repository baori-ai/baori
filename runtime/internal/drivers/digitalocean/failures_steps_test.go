package digitalocean_test

import (
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

type step = func(h *harness, s drivertest.Setup, l drivers.LocationRef, e drivers.EnvironmentRef) error

func createLocation(h *harness, s drivertest.Setup, _ drivers.LocationRef, _ drivers.EnvironmentRef) error {
	_, err := h.driver.CreateLocation(h.ctx(), s.Location)
	return err
}

func attach(h *harness, s drivertest.Setup, l drivers.LocationRef, _ drivers.EnvironmentRef) error {
	_, err := h.driver.AttachEnvironment(h.ctx(), l, s.Environment)
	return err
}

func attachAny(h *harness, s drivertest.Setup, l drivers.LocationRef, e drivers.EnvironmentRef) error {
	h.fake.fail = func(method, path string) bool {
		return method == "GET" && len(path) > len("/v2/apps/") && path[:len("/v2/apps/")] == "/v2/apps/" &&
			!contains(path, "deployments")
	}
	return attach(h, s, l, e)
}

func attachWithNewSetting(h *harness, s drivertest.Setup, l drivers.LocationRef, _ drivers.EnvironmentRef) error {
	s.Environment.Settings = map[string]string{"BAORI_NEW": "1"}
	_, err := h.driver.AttachEnvironment(h.ctx(), l, s.Environment)
	return err
}

func deployThird(h *harness, s drivertest.Setup, _ drivers.LocationRef, e drivers.EnvironmentRef) error {
	_, err := h.driver.Deploy(h.ctx(), e, s.Trusted.Image(h.t, s.Repository, drivertest.Digest(3)))
	return err
}

func rollBack(h *harness, _ drivertest.Setup, _ drivers.LocationRef, e drivers.EnvironmentRef) error {
	_, err := h.driver.Rollback(h.ctx(), e)
	return err
}

func rollBackTo(h *harness, _ drivertest.Setup, _ drivers.LocationRef, e drivers.EnvironmentRef) error {
	_, err := h.driver.RollbackTo(h.ctx(), e, drivertest.Digest(1))
	return err
}

func scaleUp(h *harness, _ drivertest.Setup, _ drivers.LocationRef, e drivers.EnvironmentRef) error {
	return h.driver.ApplyScaling(h.ctx(), e, drivers.Scaling{MemoryMB: 2048})
}

func emergency(h *harness, _ drivertest.Setup, _ drivers.LocationRef, e drivers.EnvironmentRef) error {
	return h.driver.EmergencyStop(h.ctx(), e)
}

func remove(h *harness, _ drivertest.Setup, _ drivers.LocationRef, e drivers.EnvironmentRef) error {
	_, err := h.driver.Remove(h.ctx(), e)
	return err
}

func inventory(h *harness, _ drivertest.Setup, l drivers.LocationRef, _ drivers.EnvironmentRef) error {
	_, err := h.driver.Inventory(h.ctx(), l)
	return err
}

func login(h *harness, _ drivertest.Setup, _ drivers.LocationRef, _ drivers.EnvironmentRef) error {
	_, err := h.driver.RegistryLogin(h.ctx(), 0)
	return err
}

func contains(text, part string) bool {
	for at := 0; at+len(part) <= len(text); at++ {
		if text[at:at+len(part)] == part {
			return true
		}
	}
	return false
}

func attachSlow(h *harness, s drivertest.Setup, l drivers.LocationRef, e drivers.EnvironmentRef) error {
	h.fake.slow = true
	return attach(h, s, l, e)
}
