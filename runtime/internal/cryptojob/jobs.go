package cryptojob

import (
	"bytes"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
	// The blank import registers the release build's drivers.
	_ "github.com/baori-ai/baori/runtime/internal/cryptojob/drivers"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

//nolint:gochecknoinits // FR-44: the real engine replaces notBuilt once the drivers are linked in
func init() { jobs = suiteEngine{suite: suite.Load} }

// The sealed format (FR-47): magic 0xB5 0x53, format version 0x01, cipher id, key id length, key id.
var sealedMagic = []byte{0xB5, 0x53, 0x01} //nolint:gochecknoglobals // a constant byte prefix

const (
	maxKeyID     = 32
	rawAlgorithm = "raw"
	untagged     = "aes-256-gcm-untagged"
	notOurs      = "the key was not made by this package; load it from the key store"
)

// suiteEngine does each job with the driver the suite names for it.
type suiteEngine struct {
	suite func() (*suite.Suite, error)
}

// privateBytes is how a signing key hands its private encoding to its driver.
type privateBytes interface {
	private() ([]byte, error)
}

// publicOf is the driver method that gives the public encoding of a private one.
type publicOf interface {
	Public(private []byte) ([]byte, error)
}

func (k *ecdsaKey) private() ([]byte, error) { return x509.MarshalPKCS8PrivateKey(k.key) }

// driverKey is a signing key held as its driver's private encoding.
type driverKey struct {
	material []byte
	public   PublicKey
}

func (k *driverKey) ID() KeyID                    { return k.public.ID }
func (k *driverKey) Algorithm() string            { return k.public.Algorithm }
func (k *driverKey) Generation() string           { return k.public.Generation }
func (k *driverKey) Public() PublicKey            { return k.public }
func (k *driverKey) private() ([]byte, error)     { return k.material, nil }
func (k *driverKey) String() string               { return label(k.public.ID, k.public.Algorithm) }
func (k *driverKey) GoString() string             { return k.String() }
func (k *driverKey) Format(f fmt.State, _ rune)   { _, _ = f.Write([]byte(k.String())) }
func (k *driverKey) MarshalJSON() ([]byte, error) { return json.Marshal(shown{k.ID(), k.Algorithm()}) }

func (e suiteEngine) load(job suite.Job) (*suite.Suite, error) {
	s, err := e.suite()
	if err != nil {
		return nil, refuse(job, "", ErrUnknownAlgorithm, "the crypto suite does not load; use the shipped suite")
	}
	return s, nil
}

// named finds the registered driver of alg as a D, refusing an algorithm this build has no such driver for.
func named[D driver.Driver](job suite.Job, id KeyID, alg string) (D, error) {
	d, ok := driver.Lookup(alg)
	typed, fits := d.(D)
	if !ok || !fits {
		var none D
		return none, refuse(job, id, ErrUnknownAlgorithm, "this build has no "+string(job)+" driver for "+alg)
	}
	return typed, nil
}

func signingJob(job suite.Job) bool {
	return job == suite.JobSignLongLived || job == suite.JobSignRequest
}

func (e suiteEngine) sign(job suite.Job, k PrivateKey, msg []byte) (Signature, error) {
	if k == nil || !signingJob(job) {
		return Signature{}, refuse(job, "", ErrWrongKey, "give a signing key for a signing job")
	}
	s, err := e.load(job)
	if err != nil {
		return Signature{}, err
	}
	if !contains(s.Algorithms(job), k.Algorithm()) {
		return Signature{}, refuse(job, k.ID(), ErrUnknownAlgorithm,
			"the suite does not sign with "+k.Algorithm()+" for this job; use a key of the suite's algorithm")
	}
	d, err := named[driver.SignDriver](job, k.ID(), k.Algorithm())
	if err != nil {
		return Signature{}, err
	}
	held, ok := k.(privateBytes)
	if !ok {
		return Signature{}, refuse(job, k.ID(), ErrWrongKey, notOurs)
	}
	material, err := held.private()
	if err != nil {
		return Signature{}, refuse(job, k.ID(), ErrWrongKey, "the key cannot be encoded for its driver")
	}
	value, err := d.Sign(material, msg)
	if err != nil {
		return Signature{}, refuse(job, k.ID(), ErrWrongKey, "the key is not a "+k.Algorithm()+" key")
	}
	return Signature{KeyID: k.ID(), Value: value}, nil
}

func (e suiteEngine) verify(job suite.Job, k PublicKey, msg []byte, sig Signature) error {
	if !signingJob(job) {
		return refuse(job, k.ID, ErrUnknownAlgorithm, "only the signing jobs verify signatures")
	}
	if sig.KeyID != k.ID {
		return refuse(job, sig.KeyID, ErrWrongKey, "the signature names another key than "+string(k.ID))
	}
	s, err := e.load(job)
	if err != nil {
		return err
	}
	if !s.Accepts(job, k.Algorithm, time.Now()) {
		return refuse(job, k.ID, ErrUnknownAlgorithm, "the suite does not accept "+k.Algorithm+" for this job")
	}
	d, err := named[driver.SignDriver](job, k.ID, k.Algorithm)
	if err != nil {
		return err
	}
	if !d.Fits(k.Bytes) {
		return refuse(job, k.ID, ErrWrongKey, "the key is not a "+k.Algorithm+" key")
	}
	if d.Verify(k.Bytes, msg, sig.Value) != nil {
		return refuse(job, k.ID, ErrBadSignature, "check the message and the key the signature names")
	}
	return nil
}

func (e suiteEngine) newSigningKey(job suite.Job, alg, generation string, r io.Reader) (PrivateKey, []byte, error) {
	if !signingJob(job) {
		return nil, nil, refuse(job, "", ErrUnknownAlgorithm, "only the signing jobs make signing keys")
	}
	s, err := e.load(job)
	if err != nil {
		return nil, nil, err
	}
	if !contains(s.Algorithms(job), alg) {
		return nil, nil, refuse(job, "", ErrUnknownAlgorithm, "the suite does not sign with "+alg+" for this job")
	}
	d, err := named[driver.SignDriver](job, "", alg)
	if err != nil {
		return nil, nil, err
	}
	if r == nil {
		r = rand.Reader
	}
	material, _, err := d.NewKey(r)
	if err != nil {
		return nil, nil, refuse(job, "", ErrWrongKey, "the "+alg+" driver cannot make a key")
	}
	k, err := e.parsePrivate(alg, material, generation)
	if err != nil {
		return nil, nil, err
	}
	return k, material, nil
}

func (suiteEngine) parsePrivate(alg string, material []byte, generation string) (PrivateKey, error) {
	job := suite.JobSignLongLived
	d, err := named[driver.SignDriver](job, "", alg)
	if err != nil {
		return nil, err
	}
	of, ok := d.(publicOf)
	if !ok {
		return nil, refuse(job, "", ErrUnknownAlgorithm, "the "+alg+" driver cannot read private keys")
	}
	public, err := of.Public(material)
	if err != nil {
		return nil, refuse(job, "", ErrWrongKey, "the stored private key is not a "+alg+" key")
	}
	return &driverKey{
		material: append([]byte(nil), material...),
		public:   PublicKey{ID: PublicKeyID(alg, public), Algorithm: alg, Generation: generation, Bytes: public},
	}, nil
}

func contains(names []string, name string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}

// secretOf gives the material of a secret key of alg (or a raw derived one), refusing any other key.
func secretOf(job suite.Job, k SecretKey, alg string, allowRaw bool) ([]byte, error) {
	if k == nil {
		return nil, refuse(job, "", ErrWrongKey, "give a key")
	}
	held, ok := k.(*secretKey)
	if !ok || len(held.material) == 0 {
		return nil, refuse(job, k.ID(), ErrWrongKey, notOurs)
	}
	if held.alg != alg && (!allowRaw || held.alg != rawAlgorithm) {
		return nil, refuse(job, k.ID(), ErrWrongKey, "the key is a "+held.alg+" key, not a "+alg+" key")
	}
	return held.material, nil
}

func (e suiteEngine) mac(job suite.Job, k SecretKey, msg []byte) ([]byte, error) {
	s, err := e.load(job)
	if err != nil {
		return nil, err
	}
	alg := firstOf(s.Algorithms(job))
	d, err := named[driver.MACDriver](job, idOf(k), alg)
	if err != nil {
		return nil, err
	}
	material, err := secretOf(job, k, alg, true)
	if err != nil {
		return nil, err
	}
	return d.MAC(material, msg), nil
}

func (e suiteEngine) deriveKey(secret SecretKey, salt []byte, info string, n int) ([]byte, error) {
	job := suite.JobKDF
	s, err := e.load(job)
	if err != nil {
		return nil, err
	}
	alg := firstOf(s.Algorithms(job))
	d, err := named[driver.KDFDriver](job, idOf(secret), alg)
	if err != nil {
		return nil, err
	}
	material, err := secretOf(job, secret, alg, true)
	if err != nil {
		return nil, err
	}
	out, err := d.Derive(material, salt, info, n)
	if err != nil {
		return nil, refuse(job, secret.ID(), ErrWrongKey, fmt.Sprintf("it cannot derive %d bytes; ask for 1 to 8160", n))
	}
	return out, nil
}

func (e suiteEngine) digest(msg []byte) ([]byte, error) {
	job := suite.JobDigest
	s, err := e.load(job)
	if err != nil {
		return nil, err
	}
	d, err := named[driver.DigestDriver](job, "", firstOf(s.Algorithms(job)))
	if err != nil {
		return nil, err
	}
	return d.Digest(msg), nil
}

func firstOf(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

func idOf(k SecretKey) KeyID {
	if k == nil {
		return ""
	}
	return k.ID()
}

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
