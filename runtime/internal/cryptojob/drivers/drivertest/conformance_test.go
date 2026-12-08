package drivertest_test

import (
	"crypto/rand"
	"errors"
	"io"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
	_ "github.com/baori-ai/baori/runtime/internal/cryptojob/drivers"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/drivers/drivertest"
)

const hmacName = "hmac-sha256"

func lookup(t *testing.T, name string) driver.Driver {
	t.Helper()
	d, ok := driver.Lookup(name)
	if !ok {
		t.Fatalf("%s is not registered", name)
	}
	return d
}

func TestRunPassesTheReleaseDrivers(t *testing.T) {
	ec := lookup(t, "ecdsa-p256-sha256").(driver.SignDriver)
	ml := lookup(t, "ml-dsa-65").(driver.SignDriver)
	for _, name := range []string{
		"ecdsa-p256-sha256", "ml-dsa-65", "aes-256-gcm", "aes-256-gcm-untagged", hmacName, "hkdf-sha256", "sha256",
	} {
		d := lookup(t, name)
		other := ec
		if d.Name() == ec.Name() {
			other = ml
		}
		t.Run(name, func(t *testing.T) { drivertest.Run(t, d, other) })
	}
}

// The drivers below are deliberately broken. The harness must fail each of them, so the checks themselves are
// tested: a harness that never fails proves nothing.

var errBroken = errors.New("broken on purpose")

type fakeSign struct {
	name                               string
	newKeyErr, signErr, foreignRefused bool
	verifyAccepts, fitsEverything      bool
}

func (f fakeSign) Name() string { return f.name }
func (f fakeSign) NewKey(io.Reader) ([]byte, []byte, error) {
	if f.newKeyErr {
		return nil, nil, errBroken
	}
	return []byte(f.name), []byte(f.name), nil
}

func (f fakeSign) Sign(private, _ []byte) ([]byte, error) {
	if f.signErr || (f.foreignRefused && string(private) != f.name) {
		return nil, errBroken
	}
	return []byte("sig"), nil
}

func (f fakeSign) Verify([]byte, []byte, []byte) error {
	if f.verifyAccepts {
		return nil
	}
	return errBroken
}
func (f fakeSign) Fits([]byte) bool { return f.fitsEverything }

type fakeSeal struct {
	sealErr, openErr bool
}

func (fakeSeal) Name() string   { return "fake-seal" }
func (fakeSeal) CipherID() byte { return 0x7f }
func (fakeSeal) KeySize() int   { return 32 }
func (fakeSeal) NonceSize() int { return 12 }
func (f fakeSeal) Seal(_, _, pt, _ []byte) ([]byte, error) {
	if f.sealErr {
		return nil, errBroken
	}
	return append([]byte(nil), pt...), nil
}

func (f fakeSeal) Open(_, _, ct, _ []byte) ([]byte, error) {
	if f.openErr {
		return nil, errBroken
	}
	return ct, nil
}

type fakeMAC struct {
	name string
	tag  []byte
}

func (f fakeMAC) Name() string           { return f.name }
func (f fakeMAC) MAC(_, _ []byte) []byte { return f.tag }

type fakeKDF struct {
	err, random, constant bool
}

func (fakeKDF) Name() string { return "hkdf-sha256" }
func (f fakeKDF) Derive(secret, _ []byte, _ string, n int) ([]byte, error) {
	out := make([]byte, n)
	switch {
	case f.err:
		return nil, errBroken
	case f.random:
		_, _ = rand.Read(out)
	case !f.constant:
		copy(out, secret) // ignores the info string and takes an empty secret
	}
	return out, nil
}

type fakeDigest struct{ sum []byte }

func (fakeDigest) Name() string           { return "sha256" }
func (f fakeDigest) Digest([]byte) []byte { return f.sum }

type plain struct{}

func (plain) Name() string { return "plain" }

// TestTheHarnessFailsBrokenDrivers runs each broken driver through Run in a test of its own and wants a failure.
func TestTheHarnessFailsBrokenDrivers(t *testing.T) {
	ec := lookup(t, "ecdsa-p256-sha256").(driver.SignDriver)
	ml := lookup(t, "ml-dsa-65").(driver.SignDriver)
	cases := map[string]struct {
		d     driver.Driver
		other driver.SignDriver
	}{
		"no key":          {fakeSign{name: "a", newKeyErr: true}, ec},
		"no signature":    {fakeSign{name: "a", signErr: true}, ec},
		"never verifies":  {fakeSign{name: "a"}, nil},
		"takes anything":  {fakeSign{name: "a", verifyAccepts: true, fitsEverything: true}, ml},
		"takes a key":     {fakeSign{name: "a", foreignRefused: true, fitsEverything: true}, ml},
		"seal fails":      {fakeSeal{sealErr: true}, nil},
		"open fails":      {fakeSeal{openErr: true}, nil},
		"opens anything":  {fakeSeal{}, nil},
		"empty tag":       {fakeMAC{name: hmacName}, nil},
		"constant tag":    {fakeMAC{name: hmacName, tag: []byte("t")}, nil},
		"no job":          {fakeMAC{name: "nothing", tag: []byte("t")}, nil},
		"kdf fails":       {fakeKDF{err: true}, nil},
		"kdf random":      {fakeKDF{random: true}, nil},
		"kdf constant":    {fakeKDF{constant: true}, nil},
		"kdf ignores":     {fakeKDF{}, nil},
		"empty digest":    {fakeDigest{}, nil},
		"constant digest": {fakeDigest{sum: []byte("d")}, nil},
		"unknown kind":    {plain{}, nil},
	}
	for name, c := range cases {
		ok := testing.RunTests(func(_, _ string) (bool, error) { return true, nil }, []testing.InternalTest{{
			Name: "Broken",
			F: func(t *testing.T) {
				t.Helper()
				drivertest.Run(t, c.d, c.other)
			},
		}})
		if ok {
			t.Errorf("%s: the harness passed a broken driver", name)
		}
	}
}
