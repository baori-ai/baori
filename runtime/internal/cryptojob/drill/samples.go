//go:build swapdrill

package drill

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// message and binding are the fixed drill sample and its sealing context.
//
//nolint:gochecknoglobals // fixed drill inputs
var (
	message = []byte("the swap drill sample message")
	binding = []byte("tenant-drill/memory/field")
)

func random(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

// sealSample seals under the original cipher before the switch and under the drill cipher during it.
type sealSample struct {
	old, name      string
	now            time.Time
	oldKey, newKey cryptojob.SecretKey
	oldValue       []byte
	newValue       []byte
}

func keyOf(id cryptojob.KeyID, alg string) (cryptojob.SecretKey, error) {
	d, ok := driver.Lookup(alg)
	sd, sealer := d.(driver.SealDriver)
	if !ok || !sealer {
		return nil, fmt.Errorf("%s is not a registered sealing driver", alg)
	}
	return cryptojob.NewSecretKey(id, alg, random(sd.KeySize()))
}

func (x *sealSample) before() error {
	var err error
	if x.oldKey, err = keyOf("s1:drill-before", x.old); err != nil {
		return err
	}
	if x.newKey, err = keyOf("s1:drill-during", x.name); err != nil {
		return err
	}
	x.oldValue, err = cryptojob.Seal(sealing.NewRing(x.oldKey), x.now, message, binding)
	return err
}

func (x *sealSample) during() error {
	ring := sealing.NewRing(x.newKey, x.oldKey)
	plain, opened, err := cryptojob.Open(ring, x.now, x.oldValue, binding)
	if err != nil || !bytes.Equal(plain, message) || !opened.Stale {
		return fmt.Errorf("the value sealed before does not open as stale: %w", err)
	}
	if x.newValue, err = cryptojob.Seal(ring, x.now, message, binding); err != nil {
		return err
	}
	if !x.switched() {
		return errors.New("the job did not seal with the switched cipher")
	}
	if plain, opened, err = cryptojob.Open(ring, x.now, x.newValue, binding); err != nil ||
		!bytes.Equal(plain, message) || opened.Stale {
		return fmt.Errorf("a value sealed under the switch does not open: %w", err)
	}
	return nil
}

// switched reports whether the value sealed under the switch carries the drill driver's cipher id, not the old one.
func (x *sealSample) switched() bool {
	d, _ := driver.Lookup(x.name)
	sd, ok := d.(driver.SealDriver)
	return ok && x.newValue[3] == sd.CipherID() && x.newValue[3] != x.oldValue[3]
}

func (x *sealSample) after() error {
	ring := sealing.NewRing(x.oldKey, x.newKey)
	plain, opened, err := cryptojob.Open(ring, x.now, x.oldValue, binding)
	if err != nil || !bytes.Equal(plain, message) || opened.Stale {
		return fmt.Errorf("the value sealed before does not open after switching back: %w", err)
	}
	if _, _, err := cryptojob.Open(ring, x.now, x.newValue, binding); !errors.Is(err, cryptojob.ErrUnknownCipher) {
		return fmt.Errorf("the original suite opened a value of the switched cipher: %w", err)
	}
	return nil
}

// signSample signs with the original algorithm before the switch and with the drill driver during it.
type signSample struct {
	job            suite.Job
	old, name      string
	oldKey, newKey cryptojob.PrivateKey
	oldSig, newSig cryptojob.Signature
}

func (x *signSample) before() error {
	var err error
	if x.oldKey, _, err = cryptojob.NewSigningKey(x.job, x.old, "drill-1", nil); err != nil {
		return err
	}
	x.oldSig, err = cryptojob.Sign(x.job, x.oldKey, message)
	return err
}

func (x *signSample) during() error {
	if err := cryptojob.Verify(x.job, x.oldKey.Public(), message, x.oldSig); err != nil {
		return fmt.Errorf("the signature made before does not verify: %w", err)
	}
	if _, err := cryptojob.Sign(x.job, x.oldKey, message); err == nil {
		return errors.New("the job still signs with the replaced algorithm")
	}
	var err error
	if x.newKey, _, err = cryptojob.NewSigningKey(x.job, x.name, "drill-2", nil); err != nil {
		return err
	}
	if x.newSig, err = cryptojob.Sign(x.job, x.newKey, message); err != nil {
		return err
	}
	d, _ := driver.Lookup(x.name)
	if sd, ok := d.(driver.SignDriver); !ok || sd.Verify(x.newKey.Public().Bytes, message, x.newSig.Value) != nil {
		return errors.New("the job did not sign with the switched driver")
	}
	return cryptojob.Verify(x.job, x.newKey.Public(), message, x.newSig)
}

func (x *signSample) after() error {
	if err := cryptojob.Verify(x.job, x.oldKey.Public(), message, x.oldSig); err != nil {
		return fmt.Errorf("the signature made before does not verify after switching back: %w", err)
	}
	if cryptojob.Verify(x.job, x.newKey.Public(), message, x.newSig) == nil {
		return errors.New("the original suite accepted a signature of the switched driver")
	}
	return nil
}

// valueSample computes a mac, keyed digest, derived key or digest before, during and after the switch. These have
// nothing to open: the value made before must be made again after switching back, and the switch must change it.
type valueSample struct {
	job  suite.Job
	name string
	key  []byte
	made []byte
}

func (x *valueSample) compute() ([]byte, error) {
	switch x.job {
	case suite.JobMAC:
		return cryptojob.MAC(cryptojob.RawSecret(x.key), message)
	case suite.JobKeyedDigest:
		return cryptojob.KeyedDigest(cryptojob.RawSecret(x.key), message)
	case suite.JobKDF:
		return cryptojob.DeriveKey(cryptojob.RawSecret(x.key), nil, "drill", 32)
	case suite.JobDigest, suite.JobTransit, suite.JobSignLongLived, suite.JobSignRequest, suite.JobSeal:
		return cryptojob.Digest(message)
	default:
		return cryptojob.Digest(message)
	}
}

// direct computes the same value with the named driver itself.
func (x *valueSample) direct() ([]byte, bool) {
	d, _ := driver.Lookup(x.name)
	switch x.job {
	case suite.JobMAC, suite.JobKeyedDigest:
		m, ok := d.(driver.MACDriver)
		if !ok {
			return nil, false
		}
		return m.MAC(x.key, message), true
	case suite.JobKDF:
		k, ok := d.(driver.KDFDriver)
		if !ok {
			return nil, false
		}
		out, err := k.Derive(x.key, nil, "drill", 32)
		return out, err == nil
	case suite.JobDigest, suite.JobTransit, suite.JobSignLongLived, suite.JobSignRequest, suite.JobSeal:
		return digestOf(d)
	default:
		return digestOf(d)
	}
}

func digestOf(d driver.Driver) ([]byte, bool) {
	g, ok := d.(driver.DigestDriver)
	if !ok {
		return nil, false
	}
	return g.Digest(message), true
}

func (x *valueSample) before() error {
	x.key = random(keySize)
	var err error
	x.made, err = x.compute()
	return err
}

func (x *valueSample) during() error {
	got, err := x.compute()
	if err != nil {
		return err
	}
	want, ok := x.direct()
	if !ok || !bytes.Equal(got, want) || bytes.Equal(got, x.made) {
		return errors.New("the job did not use the switched driver")
	}
	return nil
}

func (x *valueSample) after() error {
	got, err := x.compute()
	if err != nil || !bytes.Equal(got, x.made) {
		return fmt.Errorf("the value made before is not made again after switching back: %w", err)
	}
	return nil
}
