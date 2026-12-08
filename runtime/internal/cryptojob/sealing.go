package cryptojob

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
	// The blank import registers the release build's drivers.
	_ "github.com/baori-ai/baori/runtime/internal/cryptojob/drivers"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// The sealed format (FR-47): magic 0xB5 0x53, format version 0x01, cipher id, key id length, key id.
var sealedMagic = []byte{0xB5, 0x53, 0x01} //nolint:gochecknoglobals // a constant byte prefix

// sealedHeader builds the FR-47 header for a cipher id and key id.
func sealedHeader(cipherID byte, id KeyID) []byte {
	head := append(append([]byte(nil), sealedMagic...), cipherID, byte(len(id))) //nolint:gosec // id is 1..32 bytes
	return append(head, id...)
}

func adOf(head, context []byte) []byte { return append(append([]byte(nil), head...), context...) }

func (e suiteEngine) seal(ring KeyRing, now time.Time, plaintext, context []byte) ([]byte, error) {
	job := suite.JobSeal
	s, err := e.load(job)
	if err != nil {
		return nil, err
	}
	alg := s.Sealing.Cipher
	d, err := named[driver.SealDriver](job, "", alg)
	if err != nil {
		return nil, err
	}
	if ring == nil {
		return nil, refuse(job, "", ErrKeyNotFound, "give a key ring")
	}
	k, err := ring.Current(now)
	if err != nil {
		return nil, refuse(job, "", ErrKeyNotFound, "the key ring has no current key; add and announce one")
	}
	material, err := secretOf(job, k, alg, false)
	if err != nil {
		return nil, err
	}
	if !secretIDPattern.MatchString(string(k.ID())) {
		return nil, refuse(job, "", ErrWrongKey, "a sealing key id must be 1 to 32 characters of letters, digits and :._-")
	}
	head := sealedHeader(d.CipherID(), k.ID())
	nonce := make([]byte, d.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, refuse(job, k.ID(), ErrWrongKey, "no random nonce could be read")
	}
	sealed, err := d.Seal(material, nonce, plaintext, adOf(head, context))
	if err != nil {
		return nil, refuse(job, k.ID(), ErrWrongKey, "the key is not a "+alg+" key")
	}
	return append(append(head, nonce...), sealed...), nil
}

// tagged is a parsed FR-47 header.
type tagged struct {
	cipherID byte
	id       KeyID
	end      int
}

// readTagged reads the header, or reports that the value has none.
func readTagged(sealed []byte) (tagged, bool) {
	if len(sealed) < 6 || !bytes.HasPrefix(sealed, sealedMagic) {
		return tagged{}, false
	}
	n := int(sealed[4])
	end := 5 + n
	if n == 0 || n > maxKeyID || len(sealed) < end {
		return tagged{}, false
	}
	id := KeyID(sealed[5:end])
	if !secretIDPattern.MatchString(string(id)) {
		return tagged{}, false
	}
	return tagged{cipherID: sealed[3], id: id, end: end}, true
}

// cipherOf finds the accepted sealing driver with a cipher id: the suite cipher or an in-date stillAccepted one.
func cipherOf(s *suite.Suite, id byte) (driver.SealDriver, bool) {
	names := s.Algorithms(suite.JobSeal)
	for _, old := range s.StillAccepted {
		if old.Job == suite.JobSeal {
			names = append(names, old.Algorithm)
		}
	}
	for _, name := range names {
		if d, ok := driver.Lookup(name); ok {
			if sd, ok := d.(driver.SealDriver); ok && sd.CipherID() == id && id != 0 {
				return sd, true
			}
		}
	}
	return nil, false
}

func (e suiteEngine) open(ring KeyRing, now time.Time, sealed, context []byte) ([]byte, Opened, error) {
	job := suite.JobSeal
	s, err := e.load(job)
	if err != nil {
		return nil, Opened{}, err
	}
	if ring == nil {
		return nil, Opened{}, refuse(job, "", ErrKeyNotFound, "give a key ring")
	}
	head, ok := readTagged(sealed)
	if !ok {
		return openLegacy(s, ring, now, sealed, context, refuse(job, "", ErrUnknownCipher,
			"the value has no sealed-format header; seal it again"))
	}
	d, known := cipherOf(s, head.cipherID)
	if !known {
		return nil, Opened{}, refuse(job, head.id, ErrUnknownCipher,
			fmt.Sprintf("cipher id %d is not one this suite accepts; open it with a build that knows it", head.cipherID))
	}
	plaintext, opened, err := openTagged(s, ring, now, d, head, sealed, context)
	if err != nil {
		return openLegacy(s, ring, now, sealed, context, err)
	}
	return plaintext, opened, nil
}

func openTagged(s *suite.Suite, ring KeyRing, now time.Time, d driver.SealDriver, head tagged,
	sealed, context []byte,
) ([]byte, Opened, error) {
	job := suite.JobSeal
	if err := s.CheckRead(job, d.Name(), now); err != nil || !s.Accepts(job, d.Name(), now) {
		return nil, Opened{}, refuse(job, head.id, ErrUnknownCipher, d.Name()+" is no longer accepted; seal the value again")
	}
	k, err := ring.ByID(head.id)
	if err != nil || k == nil {
		return nil, Opened{}, refuse(job, head.id, ErrKeyNotFound, "the key store has no such key; restore the key folder")
	}
	material, err := secretOf(job, k, d.Name(), false)
	if err != nil {
		return nil, Opened{}, err
	}
	body := sealed[head.end:]
	if len(body) < d.NonceSize() {
		return nil, Opened{}, refuse(job, head.id, ErrWrongKey, "the value is too short to open")
	}
	plaintext, err := d.Open(material, body[:d.NonceSize()], body[d.NonceSize():], adOf(sealed[:head.end], context))
	if err != nil {
		return nil, Opened{}, refuse(job, head.id, ErrWrongKey, "the value does not open with this key and context")
	}
	stale := d.Name() != s.Sealing.Cipher || !isCurrent(ring, now, head.id)
	return plaintext, Opened{CipherID: head.cipherID, KeyID: head.id, Stale: stale}, nil
}

// isCurrent reports whether id is the ring's current key at now.
func isCurrent(ring KeyRing, now time.Time, id KeyID) bool {
	current, err := ring.Current(now)
	return err != nil || current == nil || current.ID() == id
}

// openLegacy tries a value as nonce || ciphertext under the caller's context alone, against the ring's legacy keys
// in order, only while the stillAccepted untagged entry is in date. When that fails it returns refused.
func openLegacy(s *suite.Suite, ring KeyRing, now time.Time, sealed, context []byte, refused error,
) ([]byte, Opened, error) {
	if !s.Accepts(suite.JobSeal, untagged, now) {
		return nil, Opened{}, refused
	}
	d, err := named[driver.SealDriver](suite.JobSeal, "", untagged)
	if err != nil || len(sealed) < d.NonceSize() {
		return nil, Opened{}, refused
	}
	for _, k := range ring.Legacy() {
		held, ok := k.(*secretKey)
		if !ok || len(held.material) != d.KeySize() {
			continue
		}
		nonce, body := sealed[:d.NonceSize()], sealed[d.NonceSize():]
		if plaintext, err := d.Open(held.material, nonce, body, context); err == nil {
			return plaintext, Opened{Legacy: true, KeyID: k.ID(), Stale: true}, nil
		}
	}
	return nil, Opened{}, refused
}
