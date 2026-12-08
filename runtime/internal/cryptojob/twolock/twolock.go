// Package twolock is the two-lock rule for long-lived signatures (FR-12, FR-48, FR-49, D170), the same rule as Node
// packages/contract/src/crypto/twolock.ts. A long-lived document is signed by one key generation: one key per
// algorithm of the suite's signing.longLived, each signature naming its key id. The locks a verifier requires are read
// from its own suite, never from the message, its label or its payload type. A generation passes only when each
// required algorithm has exactly one valid signature from a key of that generation; a key whose algorithm the suite
// does not know refuses the whole envelope; a signature whose key id is not known is not counted. The "one valid
// signature of a known key passes" rule of single-lock DSSE is never used here.
//
// This package imports nothing from dsse, egret or memory; they import it. Everything cryptographic goes through the
// cryptojob jobs.
package twolock

import (
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// job is the one job this package signs and verifies for.
const job = suite.JobSignLongLived

// Generation is one key generation: one private key per algorithm of the suite's signing.longLived.
type Generation struct {
	ID   string
	Keys []cryptojob.PrivateKey
}

// KeySet resolves a key id to exactly one public key, with its algorithm, generation and validity.
type KeySet interface {
	ByID(id cryptojob.KeyID) (cryptojob.PublicKey, bool)
}

func refuse(id cryptojob.KeyID, err error, reason string) *cryptojob.Refusal {
	return &cryptojob.Refusal{Job: job, KeyID: id, Reason: reason, Err: err}
}

// required is the suite's signing.longLived algorithms, in file order.
func required() ([]string, error) {
	s, err := suite.Load()
	if err != nil {
		return nil, refuse("", cryptojob.ErrUnknownAlgorithm, "the crypto suite does not load; use the shipped suite")
	}
	return s.Algorithms(job), nil
}

// Sign signs msg with every key of g: one signature per suite signing.longLived algorithm, in suite order. It refuses
// a generation missing a key of a required algorithm, holding two keys of one, holding a key of another algorithm or
// a key of another generation.
func Sign(g Generation, msg []byte) ([]cryptojob.Signature, error) {
	algs, err := required()
	if err != nil {
		return nil, err
	}
	byAlg, err := locksOf(g, algs)
	if err != nil {
		return nil, err
	}
	sigs := make([]cryptojob.Signature, 0, len(algs))
	for _, alg := range algs {
		k, ok := byAlg[alg]
		if !ok {
			return nil, refuse("", cryptojob.ErrKeyNotFound,
				"generation "+g.ID+" has no "+alg+" key; a long-lived signature needs one key per lock")
		}
		sig, err := cryptojob.Sign(job, k, msg)
		if err != nil {
			return nil, err
		}
		sigs = append(sigs, sig)
	}
	return sigs, nil
}

// locksOf is g's keys by algorithm, refusing a missing key, a key of another generation or algorithm, and two keys
// of one algorithm.
func locksOf(g Generation, algs []string) (map[string]cryptojob.PrivateKey, error) {
	byAlg := map[string]cryptojob.PrivateKey{}
	for _, k := range g.Keys {
		if k == nil {
			return nil, refuse("", cryptojob.ErrWrongKey, "a generation holds a missing key; give every lock's key")
		}
		_, twice := byAlg[k.Algorithm()]
		switch {
		case k.Generation() != g.ID:
			return nil, refuse(k.ID(), cryptojob.ErrWrongKey,
				"the key belongs to generation "+k.Generation()+", not "+g.ID+"; sign with the keys of one generation")
		case !slices.Contains(algs, k.Algorithm()):
			return nil, refuse(k.ID(), cryptojob.ErrUnknownAlgorithm,
				"the suite does not sign long-lived documents with "+k.Algorithm())
		case twice:
			return nil, refuse(k.ID(), cryptojob.ErrWrongKey, "generation "+g.ID+" holds two "+k.Algorithm()+" keys")
		}
		byAlg[k.Algorithm()] = k
	}
	return byAlg, nil
}

// tally is what one generation's signatures add up to: per algorithm, how many signatures name it and how many of
// those verify, and the newest validFrom of its keys.
type tally struct {
	named, valid map[string]int
	from         time.Time
}

// rule is the two-lock rule of one suite over one envelope.
type rule struct {
	suite   *suite.Suite
	algs    []string
	now     time.Time
	tallies map[string]*tally
}

// counts says whether a signature under k is counted: a required lock valid from now on. A key of a stillAccepted
// algorithm is not counted; a key of an algorithm the suite does not know refuses the whole envelope.
func (r *rule) counts(k cryptojob.PublicKey) (bool, error) {
	if !slices.Contains(r.algs, k.Algorithm) {
		if r.suite.Accepts(job, k.Algorithm, r.now) {
			return false, nil
		}
		return false, refuse(k.ID, cryptojob.ErrUnknownAlgorithm,
			"the key is a "+k.Algorithm+" key, which the suite does not know; the envelope is refused")
	}
	return !k.ValidFrom.After(r.now), nil
}

// add counts one signature under k in k's generation.
func (r *rule) add(k cryptojob.PublicKey, msg []byte, sig cryptojob.Signature) {
	t := r.tallies[k.Generation]
	if t == nil {
		t = &tally{named: map[string]int{}, valid: map[string]int{}}
		r.tallies[k.Generation] = t
	}
	if k.ValidFrom.After(t.from) {
		t.from = k.ValidFrom
	}
	t.named[k.Algorithm]++
	if cryptojob.Verify(job, k, msg, sig) == nil {
		t.valid[k.Algorithm]++
	}
}

// whole says whether a generation has exactly one signature of each required lock and that one verifies.
func (r *rule) whole(t *tally) bool {
	for _, alg := range r.algs {
		if t.named[alg] != 1 || t.valid[alg] != 1 {
			return false
		}
	}
	return true
}

// passed is the newest whole generation, or none.
func (r *rule) passed() string {
	passed, newest := "", time.Time{}
	for generation, t := range r.tallies {
		newer := passed == "" || t.from.After(newest) || (t.from.Equal(newest) && generation > passed)
		if r.whole(t) && newer {
			passed, newest = generation, t.from
		}
	}
	return passed
}

// Verify checks sigs over msg under keys at now and gives the generation that passed. Each signature's key id
// resolves to one key and its generation; an unknown key id is not counted, and a key whose validFrom is after now is
// not counted. A key of an algorithm the suite does not know refuses the whole envelope with ErrUnknownAlgorithm; a
// key of a stillAccepted algorithm is not counted. A generation passes only when each required algorithm has exactly
// one signature from it and that one verifies (a duplicate, missing or invalid lock fails the generation). The newest
// whole generation is the one named; with none, the envelope is refused with ErrBadSignature.
func Verify(keys KeySet, msg []byte, sigs []cryptojob.Signature, now time.Time) (string, error) {
	s, err := suite.Load()
	if err != nil {
		return "", refuse("", cryptojob.ErrUnknownAlgorithm, "the crypto suite does not load; use the shipped suite")
	}
	r := &rule{suite: s, algs: s.Algorithms(job), now: now, tallies: map[string]*tally{}}
	for _, sig := range sigs {
		k, ok := keys.ByID(sig.KeyID)
		if !ok {
			continue
		}
		counted, err := r.counts(k)
		if err != nil {
			return "", err
		}
		if counted {
			r.add(k, msg, sig)
		}
	}
	if passed := r.passed(); passed != "" {
		return passed, nil
	}
	return "", refuse("", cryptojob.ErrBadSignature,
		"no key generation carries one valid "+strings.Join(r.algs, " and one valid ")+" signature")
}
