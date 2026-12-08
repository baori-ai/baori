package driver_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
)

type fake string

func (f fake) Name() string { return string(f) }

func mustPanic(t *testing.T, what string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s did not panic", what)
		}
	}()
	fn()
}

func TestRegisterLookupAndRegistered(t *testing.T) {
	driver.Register(fake("registry-test-alg"))
	d, ok := driver.Lookup("registry-test-alg")
	if !ok || d.Name() != "registry-test-alg" || !driver.Registered("registry-test-alg") {
		t.Fatal("a registered driver is not found")
	}
	if _, ok := driver.Lookup("registry-test-missing"); ok || driver.Registered("registry-test-missing") {
		t.Fatal("an unregistered name was found")
	}
}

func TestRegisterRefusesBadDrivers(t *testing.T) {
	driver.Register(fake("registry-test-dup"))
	mustPanic(t, "a duplicate", func() { driver.Register(fake("registry-test-dup")) })
	mustPanic(t, "a nil driver", func() { driver.Register(nil) })
	mustPanic(t, "an unnamed driver", func() { driver.Register(fake("")) })
}
