package cryptojob

import (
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
