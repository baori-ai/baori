//go:build softwarekey

package main

import (
	"os"
	"time"
)

// marker is how a build with a software key is told from a release. It is passed to a function, as the compiler keeps
// no text of a string that is only compared.
const marker = "baori-software-key-test-build"

// installedDevice is the test build: a key in software behind any library, with a stand-in for the PIN window. It names
// its store software, which Baori never takes for a person's presence, and the release build does not contain it.
func installedDevice() (keyDevice, time.Duration) {
	return &pivKey{
		load:      func() (library, error) { return loaded(os.Getenv("BAORI_TEST_PKCS11")) },
		window:    pinWindow{program: os.Getenv("BAORI_TEST_PINENTRY"), env: os.Getenv},
		keyStore:  "software",
		fidoOnly:  func() bool { return os.Getenv(marker) != "" },
		acceptsHW: func(uint) bool { return true },
	}, 2 * time.Second
}
