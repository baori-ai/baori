package driver

import (
	"fmt"
	"sync"
)

// registry holds every registered driver by algorithm name. Drivers register from their init functions.
//
//nolint:gochecknoglobals // the one driver registry of the process
var registry = struct {
	sync.RWMutex
	byName map[string]Driver
}{byName: map[string]Driver{}}

// Register adds d under its name. It panics on a nil driver, an empty name or a name already registered, so two
// drivers can never claim one algorithm.
func Register(d Driver) {
	if d == nil || d.Name() == "" {
		panic("driver: Register of a nil or unnamed driver") //nolint:forbidigo // FR-46: a bad driver is a build bug
	}
	name := d.Name()
	registry.Lock()
	defer registry.Unlock()
	if _, taken := registry.byName[name]; taken {
		panic(fmt.Sprintf("driver: Register called twice for %s", name)) //nolint:forbidigo // FR-46 panics on a duplicate
	}
	registry.byName[name] = d
}

// Lookup returns the driver registered under name.
func Lookup(name string) (Driver, bool) {
	registry.RLock()
	defer registry.RUnlock()
	d, ok := registry.byName[name]
	return d, ok
}

// Registered reports whether a driver is registered under name.
func Registered(name string) bool {
	_, ok := Lookup(name)
	return ok
}
