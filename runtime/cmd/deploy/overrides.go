package main

import "testing"

// overridesAllowed says whether this build reads the test-only pin and key files: a go test binary, or a binary built
// with the deploytest tag. A shipped build is neither, so it reads only the embedded pin and release key.
//
//nolint:gochecknoglobals // a test swaps it to act as a shipped build
var overridesAllowed = func() bool { return deployTestTag || testing.Testing() }

// overrideOf reads one test-only setting, or nothing in a shipped build.
func overrideOf(env func(string) string, key string) string {
	if !overridesAllowed() {
		return ""
	}
	return env(key)
}
