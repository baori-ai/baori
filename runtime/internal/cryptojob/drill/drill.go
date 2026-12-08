//go:build swapdrill

package drill

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha512"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// Name is the algorithm name of the drill driver, and CipherID its sealed-format cipher id.
const (
	Name     = "swap-drill"
	CipherID = 0xFE
	keySize  = 32
)

//nolint:gochecknoinits // FR-46: drivers register from init; this one only in a swapdrill build
func init() { driver.Register(Driver{}) }

// Driver is the swap-drill driver for every job.
type Driver struct{}

var errKey = errors.New("swap-drill: the key is not a swap-drill key")

// Name is the suite name.
func (Driver) Name() string { return Name }

// NewKey makes an Ed25519 key; the private encoding is the 32-byte seed.
func (Driver) NewKey(r io.Reader) (private, public []byte, err error) {
	if r == nil {
		r = rand.Reader
	}
	seed := make([]byte, ed25519.SeedSize)
	if _, err := io.ReadFull(r, seed); err != nil {
		return nil, nil, errors.New("swap-drill: cannot read a seed")
	}
	return seed, publicOf(seed), nil
}

// publicOf is the public half of an Ed25519 private key made from seed: its last 32 bytes.
func publicOf(seed []byte) []byte {
	return append([]byte(nil), ed25519.NewKeyFromSeed(seed)[ed25519.SeedSize:]...)
}

// Public gives the public key of a seed.
func (d Driver) Public(private []byte) ([]byte, error) {
	if len(private) != ed25519.SeedSize {
		return nil, errKey
	}
	return publicOf(private), nil
}

// Sign signs msg with the seed.
func (Driver) Sign(private, msg []byte) ([]byte, error) {
	if len(private) != ed25519.SeedSize {
		return nil, errKey
	}
	return ed25519.Sign(ed25519.NewKeyFromSeed(private), msg), nil
}

// Verify checks an Ed25519 signature.
func (d Driver) Verify(public, msg, sig []byte) error {
	if !d.Fits(public) || !ed25519.Verify(public, msg, sig) {
		return errors.New("swap-drill: the signature does not verify")
	}
	return nil
}

// Fits reports whether public is a raw Ed25519 public key.
func (Driver) Fits(public []byte) bool { return len(public) == ed25519.PublicKeySize }

// CipherID is the test-only FR-47 id.
func (Driver) CipherID() byte { return CipherID }

// KeySize is the AES-256 key size.
func (Driver) KeySize() int { return keySize }

// NonceSize is the GCM nonce size.
func (Driver) NonceSize() int { return 12 }

func aead(key []byte) (cipher.AEAD, error) {
	if len(key) != keySize {
		return nil, errKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errKey
	}
	return cipher.NewGCM(block)
}

// Seal seals with AES-256-GCM.
func (Driver) Seal(key, nonce, plaintext, ad []byte) ([]byte, error) {
	a, err := aead(key)
	if err != nil {
		return nil, err
	}
	if len(nonce) != a.NonceSize() {
		return nil, errors.New("swap-drill: the nonce is the wrong size")
	}
	return a.Seal(nil, nonce, plaintext, ad), nil
}

// Open opens with AES-256-GCM.
func (Driver) Open(key, nonce, ciphertext, ad []byte) ([]byte, error) {
	a, err := aead(key)
	if err != nil {
		return nil, err
	}
	if len(nonce) != a.NonceSize() {
		return nil, errors.New("swap-drill: the nonce is the wrong size")
	}
	return a.Open(nil, nonce, ciphertext, ad)
}

// MAC is HMAC-SHA512.
func (Driver) MAC(key, msg []byte) []byte {
	m := hmac.New(sha512.New, key)
	m.Write(msg)
	return m.Sum(nil)
}

// Derive is HKDF-SHA512.
func (Driver) Derive(secret, salt []byte, info string, n int) ([]byte, error) {
	if len(secret) == 0 {
		return nil, errKey
	}
	return hkdf.Key(sha512.New, secret, salt, info, n)
}

// Digest is SHA-512.
func (Driver) Digest(msg []byte) []byte {
	sum := sha512.Sum512(msg)
	return sum[:]
}

// Swap is one switch of the drill: the lock at Lock of job Job (Lock is 0 for a job with one algorithm).
type Swap struct {
	Job  suite.Job
	Lock int
}

func (w Swap) String() string {
	if w.Job == suite.JobSignLongLived {
		return fmt.Sprintf("%s lock %d", w.Job, w.Lock+1)
	}
	return string(w.Job)
}

// Swaps lists every switch of s: each job but transit, and each lock of a job with several. Transit names a TLS key
// exchange group that Go's TLS stack carries out, not a driver, so no drill driver can stand in for it.
func Swaps(s *suite.Suite) []Swap {
	var out []Swap
	for _, j := range suite.Jobs() {
		if j == suite.JobTransit {
			continue
		}
		for i := range s.Algorithms(j) {
			out = append(out, Swap{Job: j, Lock: i})
		}
	}
	return out
}

// Switch returns a copy of the suite file base with the swap's algorithm replaced by name and the replaced one added
// to stillAccepted for the job until until. base itself is never changed.
func Switch(base []byte, w Swap, name string, until time.Time) ([]byte, error) {
	s, err := suite.Parse(base)
	if err != nil {
		return nil, err
	}
	names := s.Algorithms(w.Job)
	if w.Lock < 0 || w.Lock >= len(names) {
		return nil, fmt.Errorf("the suite has no %s", w)
	}
	old := names[w.Lock]
	names[w.Lock] = name
	var file map[string]any
	if err := json.Unmarshal(base, &file); err != nil {
		return nil, err
	}
	if err := setJob(file, w.Job, names); err != nil {
		return nil, err
	}
	accepted, _ := file["stillAccepted"].([]any)
	file["stillAccepted"] = append(accepted, map[string]any{
		"job": string(w.Job), "algorithm": old, "endDate": until.UTC().Format(time.DateOnly),
	})
	return json.Marshal(file)
}

func setJob(file map[string]any, j suite.Job, names []string) error {
	joined := names[0]
	for _, n := range names[1:] {
		joined += "+" + n
	}
	group := map[suite.Job][2]string{
		suite.JobSignLongLived: {"signing", "longLived"}, suite.JobSignRequest: {"signing", "request"},
		suite.JobSeal: {"sealing", "cipher"},
	}
	path, nested := group[j]
	if !nested {
		file[string(j)] = joined
		return nil
	}
	inner, ok := file[path[0]].(map[string]any)
	if !ok {
		return fmt.Errorf("the suite has no %s group", path[0])
	}
	inner[path[1]] = joined
	return nil
}

// Use makes every job read s until restore is called; cryptojob.UseSuite in a swapdrill build.
type Use func(s *suite.Suite) (restore func())

// sample is the data one swap makes before the switch and checks during and after it.
type sample interface {
	before() error
	during() error
	after() error
}

// Step runs one swap: sample data under the original suite, the switch to the driver called name, and the switch
// back. It returns nil only when the data made before still opens or verifies at each point and the job really used
// the drill driver while switched. Errors name the swap only, never a key or a value.
func Step(base []byte, w Swap, name string, now time.Time, use Use) error {
	original, err := checked(base)
	if err != nil {
		return fmt.Errorf("%s: the original suite: %w", w, err)
	}
	copied, err := Switch(base, w, name, now.AddDate(1, 0, 0))
	if err != nil {
		return fmt.Errorf("%s: %w", w, err)
	}
	switched, err := checked(copied)
	if err != nil {
		return fmt.Errorf("%s: the switched suite: %w", w, err)
	}
	data, err := sampleFor(w, original, name, now)
	if err != nil {
		return err
	}
	for _, phase := range []struct {
		name string
		s    *suite.Suite
		run  func() error
	}{
		{"before the switch", original, data.before},
		{"during the switch", switched, data.during},
		{"after switching back", original, data.after},
	} {
		restore := use(phase.s)
		err := phase.run()
		restore()
		if err != nil {
			return fmt.Errorf("%s %s: %w", w, phase.name, err)
		}
	}
	return nil
}

// Run runs Step for every swap of base, one after another, and returns each failure.
func Run(base []byte, name string, now time.Time, use Use) []error {
	s, err := suite.Parse(base)
	if err != nil {
		return []error{err}
	}
	var failed []error
	for _, w := range Swaps(s) {
		if err := Step(base, w, name, now, use); err != nil {
			failed = append(failed, err)
		}
	}
	return failed
}

// drillBuild is what a swapdrill build carries: the release algorithms (transit's key exchange is a TLS group, not a
// driver) and every registered driver.
func drillBuild(name string) bool { return suite.Production(name) || driver.Registered(name) }

func checked(b []byte) (*suite.Suite, error) {
	s, err := suite.Parse(b)
	if err != nil {
		return nil, err
	}
	if err := s.Validate(time.Now(), drillBuild); err != nil {
		return nil, err
	}
	return s, nil
}

func sampleFor(w Swap, original *suite.Suite, name string, now time.Time) (sample, error) {
	old := original.Algorithms(w.Job)[w.Lock]
	switch w.Job {
	case suite.JobSeal:
		return &sealSample{old: old, name: name, now: now}, nil
	case suite.JobSignLongLived, suite.JobSignRequest:
		return &signSample{job: w.Job, old: old, name: name}, nil
	case suite.JobMAC, suite.JobKeyedDigest, suite.JobKDF, suite.JobDigest:
		return &valueSample{job: w.Job, name: name}, nil
	case suite.JobTransit:
		return nil, fmt.Errorf("%s: transit names a TLS group, which no drill driver stands in for", w)
	default:
		return nil, fmt.Errorf("%s: the drill has no sample for this job", w)
	}
}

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
