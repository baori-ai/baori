// Package drivertest is the shared conformance harness every Go crypto driver passes (FR-46, AC-7): a round trip
// works, and a wrong key, a tampered message and a key of another algorithm are refused. A keyless digest driver
// runs the round trip and tampered message cases only. The Node drivers pass the same four cases (conformance.ts).
package drivertest

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// The four case names, as the Node harness names them.
const (
	RoundTrip       = "round trip"
	WrongKey        = "wrong key"
	TamperedMessage = "tampered message"
	OtherAlgorithm  = "other algorithm"
)

// message is what every case signs, seals, stamps or derives from.
var message = []byte("the shared driver conformance message") //nolint:gochecknoglobals // fixed test input

// Run runs the cases for d. other is a signing driver of another algorithm whose keys d must refuse; it is only
// read for a signing driver.
func Run(t *testing.T, d driver.Driver, other driver.SignDriver) {
	t.Helper()
	switch typed := d.(type) {
	case driver.SignDriver:
		runSign(t, typed, other)
	case driver.SealDriver:
		runSeal(t, typed)
	case driver.MACDriver:
		runMAC(t, typed)
	case driver.KDFDriver:
		runKDF(t, typed)
	case driver.DigestDriver:
		runDigest(t, typed)
	default:
		t.Fatalf("%s is no known kind of driver", d.Name())
	}
}

func random(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

func tampered(b []byte) []byte {
	out := append([]byte(nil), b...)
	out[len(out)/2] ^= 0x01
	return out
}

func newKey(t *testing.T, d driver.SignDriver) (private, public []byte) {
	t.Helper()
	private, public, err := d.NewKey(rand.Reader)
	if err != nil {
		t.Fatalf("%s: NewKey: %v", d.Name(), err)
	}
	return private, public
}

func runSign(t *testing.T, d driver.SignDriver, other driver.SignDriver) {
	t.Helper()
	private, public := newKey(t, d)
	sig, err := d.Sign(private, message)
	if err != nil {
		t.Fatalf("%s: Sign: %v", d.Name(), err)
	}
	t.Run(RoundTrip, func(t *testing.T) {
		if err := d.Verify(public, message, sig); err != nil || !d.Fits(public) {
			t.Fatalf("%s: a fresh signature does not verify: %v", d.Name(), err)
		}
	})
	t.Run(WrongKey, func(t *testing.T) {
		_, stranger := newKey(t, d)
		if d.Verify(stranger, message, sig) == nil {
			t.Fatalf("%s: another key verified the signature", d.Name())
		}
	})
	t.Run(TamperedMessage, func(t *testing.T) {
		if d.Verify(public, tampered(message), sig) == nil || d.Verify(public, message, tampered(sig)) == nil {
			t.Fatalf("%s: a tampered message or signature verified", d.Name())
		}
	})
	t.Run(OtherAlgorithm, func(t *testing.T) { refusesOtherSigner(t, d, other, sig) })
}

func refusesOtherSigner(t *testing.T, d, other driver.SignDriver, sig []byte) {
	t.Helper()
	if other == nil || other.Name() == d.Name() {
		t.Fatalf("%s: give a signing driver of another algorithm", d.Name())
	}
	otherPrivate, otherPublic := newKey(t, other)
	if _, err := d.Sign(otherPrivate, message); err == nil {
		t.Fatalf("%s signed with a %s private key", d.Name(), other.Name())
	}
	if d.Fits(otherPublic) || d.Verify(otherPublic, message, sig) == nil {
		t.Fatalf("%s took a %s public key", d.Name(), other.Name())
	}
}

func runSeal(t *testing.T, d driver.SealDriver) {
	t.Helper()
	key, nonce, ad := random(t, d.KeySize()), random(t, d.NonceSize()), []byte("tenant-a/memory/field")
	sealed, err := d.Seal(key, nonce, message, ad)
	if err != nil {
		t.Fatalf("%s: Seal: %v", d.Name(), err)
	}
	t.Run(RoundTrip, func(t *testing.T) {
		opened, err := d.Open(key, nonce, sealed, ad)
		if err != nil || !bytes.Equal(opened, message) {
			t.Fatalf("%s: a sealed value does not open: %v", d.Name(), err)
		}
	})
	t.Run(WrongKey, func(t *testing.T) {
		if _, err := d.Open(random(t, d.KeySize()), nonce, sealed, ad); err == nil {
			t.Fatalf("%s: another key opened the value", d.Name())
		}
	})
	t.Run(TamperedMessage, func(t *testing.T) {
		_, errBody := d.Open(key, nonce, tampered(sealed), ad)
		_, errAD := d.Open(key, nonce, sealed, []byte("tenant-b/memory/field"))
		if errBody == nil || errAD == nil {
			t.Fatalf("%s: a tampered value or context opened", d.Name())
		}
	})
	t.Run(OtherAlgorithm, func(t *testing.T) {
		for _, size := range []int{16, 24, 64} { // AES-128, AES-192 and HMAC-sized keys
			short := random(t, size)
			_, errSeal := d.Seal(short, nonce, message, ad)
			_, errOpen := d.Open(short, nonce, sealed, ad)
			if errSeal == nil || errOpen == nil {
				t.Fatalf("%s took a %d-byte key of another algorithm", d.Name(), size)
			}
		}
	})
}

// jobsOf returns the shipped suite's jobs whose algorithm is name.
func jobsOf(t *testing.T, name string) []suite.Job {
	t.Helper()
	s, err := suite.Load()
	if err != nil {
		t.Fatal(err)
	}
	var out []suite.Job
	for _, j := range suite.Jobs() {
		for _, alg := range s.Algorithms(j) {
			if alg == name {
				out = append(out, j)
			}
		}
	}
	return out
}

// refusesOtherAlgorithm checks that the job refuses a secret key labelled with another algorithm. Raw key bytes
// carry no algorithm, so for stamps and key splitting the job, reading the key's label, is what refuses.
func refusesOtherAlgorithm(t *testing.T, name string, run func(job suite.Job, k cryptojob.SecretKey) error) {
	t.Helper()
	jobs := jobsOf(t, name)
	if len(jobs) == 0 {
		t.Fatalf("no job of the shipped suite uses %s", name)
	}
	k, err := cryptojob.NewSecretKey("s1:other-algorithm", "aes-256-gcm", random(t, 32))
	if err != nil {
		t.Fatal(err)
	}
	for _, job := range jobs {
		if err := run(job, k); !errors.Is(err, cryptojob.ErrWrongKey) {
			t.Fatalf("the %s job took an aes-256-gcm key for %s: %v", job, name, err)
		}
	}
}

func runMAC(t *testing.T, d driver.MACDriver) {
	t.Helper()
	key := random(t, 32)
	tag := d.MAC(key, message)
	t.Run(RoundTrip, func(t *testing.T) {
		if len(tag) == 0 || !bytes.Equal(d.MAC(key, message), tag) {
			t.Fatalf("%s: the same key and message give another tag", d.Name())
		}
	})
	t.Run(WrongKey, func(t *testing.T) {
		if bytes.Equal(d.MAC(random(t, 32), message), tag) {
			t.Fatalf("%s: another key gave the same tag", d.Name())
		}
	})
	t.Run(TamperedMessage, func(t *testing.T) {
		if bytes.Equal(d.MAC(key, tampered(message)), tag) {
			t.Fatalf("%s: a tampered message gave the same tag", d.Name())
		}
	})
	t.Run(OtherAlgorithm, func(t *testing.T) {
		refusesOtherAlgorithm(t, d.Name(), func(job suite.Job, k cryptojob.SecretKey) error {
			if job == suite.JobKeyedDigest {
				_, err := cryptojob.KeyedDigest(k, message)
				return err
			}
			_, err := cryptojob.MAC(k, message)
			return err
		})
	})
}

func runKDF(t *testing.T, d driver.KDFDriver) {
	t.Helper()
	secret, salt := random(t, 32), []byte("salt")
	derived, err := d.Derive(secret, salt, "conformance", 32)
	if err != nil {
		t.Fatalf("%s: Derive: %v", d.Name(), err)
	}
	t.Run(RoundTrip, func(t *testing.T) {
		again, err := d.Derive(secret, salt, "conformance", 32)
		if err != nil || !bytes.Equal(again, derived) || len(derived) != 32 {
			t.Fatalf("%s: the same input derives other bytes: %v", d.Name(), err)
		}
	})
	t.Run(WrongKey, func(t *testing.T) {
		other, err := d.Derive(random(t, 32), salt, "conformance", 32)
		if err != nil || bytes.Equal(other, derived) {
			t.Fatalf("%s: another secret derived the same bytes", d.Name())
		}
		if _, err := d.Derive(nil, salt, "conformance", 32); err == nil {
			t.Fatalf("%s: an empty secret was taken", d.Name())
		}
	})
	t.Run(TamperedMessage, func(t *testing.T) {
		other, err := d.Derive(secret, salt, "conformance!", 32)
		if err != nil || bytes.Equal(other, derived) {
			t.Fatalf("%s: another info string derived the same bytes", d.Name())
		}
	})
	t.Run(OtherAlgorithm, func(t *testing.T) {
		refusesOtherAlgorithm(t, d.Name(), func(_ suite.Job, k cryptojob.SecretKey) error {
			_, err := cryptojob.DeriveKey(k, salt, "conformance", 32)
			return err
		})
	})
}

func runDigest(t *testing.T, d driver.DigestDriver) {
	t.Helper()
	sum := d.Digest(message)
	t.Run(RoundTrip, func(t *testing.T) {
		if len(sum) == 0 || !bytes.Equal(d.Digest(message), sum) {
			t.Fatalf("%s: the same message gives another digest", d.Name())
		}
	})
	t.Run(TamperedMessage, func(t *testing.T) {
		if bytes.Equal(d.Digest(tampered(message)), sum) {
			t.Fatalf("%s: a tampered message gave the same digest", d.Name())
		}
	})
}
