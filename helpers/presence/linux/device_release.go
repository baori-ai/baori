//go:build !softwarekey

package main

import (
	"os"
	"time"

	"github.com/miekg/pkcs11"
)

const settingsFile = "/etc/baori/presence-helper.json"

// installedDevice is the hardware key behind the library the administrator named. A slot its library does not call
// hardware is never used, so a key in software cannot pass for one.
func installedDevice() (keyDevice, time.Duration) {
	return &pivKey{
		load: func() (library, error) {
			path, err := libraryFrom(settingsFile, 0)
			if err != nil {
				return nil, err
			}
			return loaded(path)
		},
		window:    pinWindow{program: "/usr/bin/pinentry", env: os.Getenv},
		keyStore:  "hardware-key",
		fidoOnly:  func() bool { return fidoOnly("/sys/class/hidraw") },
		acceptsHW: func(flags uint) bool { return flags&pkcs11.CKF_HW_SLOT != 0 },
	}, 55 * time.Second
}
