package cryptojob

import (
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/driver"
	// The blank import registers the release build's drivers.
	_ "github.com/baori-ai/baori/runtime/internal/cryptojob/drivers"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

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
