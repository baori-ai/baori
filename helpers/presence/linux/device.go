package main

import (
	"bytes"
	"os"
	"path/filepath"

	"github.com/miekg/pkcs11"
)

// loaded opens a PKCS#11 library by its path.
func loaded(path string) (library, error) {
	opened := pkcs11.New(path)
	if opened == nil {
		return nil, deviceFailed("The PKCS#11 library of the hardware key does not load. Install it again.")
	}
	return opened, nil
}

// fidoOnly reports whether a FIDO2 security key is connected, by the usage page F1D0 in its report descriptor. It is
// asked only when no PIV key was found.
func fidoOnly(devices string) bool {
	found, err := filepath.Glob(filepath.Join(devices, "*", "device", "report_descriptor"))
	if err != nil {
		return false
	}
	for _, file := range found {
		text, err := os.ReadFile(file) //nolint:gosec // The files are the kernel's own list of devices.
		if err == nil && bytes.HasPrefix(text, []byte{0x06, 0xD0, 0xF1}) {
			return true
		}
	}
	return false
}
