package main

import (
	"path/filepath"
	"testing"
)

// tsFixture reads the pin settings from a folder of files the Node release tools wrote: the pin file and the release
// key file, with the pin file named by pin.
func tsFixture(pin string) func(string) string {
	dir := filepath.Join("testdata", "tsinterop")
	return func(key string) string {
		switch key {
		case PinFileKey:
			return filepath.Join(dir, pin)
		case PinKeyFileKey:
			return filepath.Join(dir, "release-key.pub")
		}
		return ""
	}
}

// @obligation AC-21
// TestAPinTheNodeReleaseToolsWroteVerifiesUnderTheirReleaseKey proves the Go deploy check accepts the runtime and
// connector images of a pin file and release key file written by the Node tools (key records, one entry per lock),
// and refuses a pin that carries only one lock, so the two languages agree on the pin format.
func TestAPinTheNodeReleaseToolsWroteVerifiesUnderTheirReleaseKey(t *testing.T) {
	env := tsFixture("runtime-pin.json")
	key, err := releaseKey(env)
	if err != nil {
		t.Fatalf("the release key file the Node tools wrote does not read: %v", err)
	}
	pin, err := readPin(env)
	if err != nil {
		t.Fatalf("the pin file the Node tools wrote does not read: %v", err)
	}
	if _, err := pin.Runtime.check(key); err != nil {
		t.Fatalf("the runtime image of the Node pin was refused: %v", err)
	}
	if _, err := pin.Connector.check(key); err != nil {
		t.Fatalf("the connector image of the Node pin was refused: %v", err)
	}
	one, err := readPin(tsFixture("runtime-pin-one-lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := one.Runtime.check(key); err == nil {
		t.Fatal("a pin signed by one lock passed")
	}
}
