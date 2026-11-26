package policy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// pinsFolder holds, beside the policies, the policy each release sequence was first admitted under, one write-once
// file per environment and sequence.
const pinsFolder = "pins"

// environmentPattern is a concrete environment name as a server runs it, safe as part of a file name.
var environmentPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// ErrPinned marks a release sequence already pinned to another policy: a release sequence keeps the policy it was
// first admitted under.
var ErrPinned = errors.New(
	"this release sequence was admitted under another trust policy; release again with a new sequence under the " +
		"current policy")

// Expired refuses production with production-policy-expired once the policy in force is past its expires_at by the
// server's own clock, until a renewal arrives; staging never calls it. A policy whose expiry does not read is expired.
func Expired(policy contract.TrustPolicy, now time.Time) error {
	expires, err := instant(policy.ExpiresAt)
	if err != nil || !now.Before(expires) {
		return chain.Refuse(chain.CodePolicyExpired)
	}
	return nil
}

// Alarm is what observed state raises about the trust policy on this server: whether the policy in force has expired,
// and the last break glass, nil when it never ran.
type Alarm struct {
	Expired bool
	Glass   *GlassWarning
}

// Alarm reads the alarms of the policy store at now. Before the first policy nothing has expired.
func (s *Store) Alarm(now time.Time) (Alarm, error) {
	var alarm Alarm
	current, ok, err := s.Current()
	if err != nil {
		return Alarm{}, err
	}
	if ok {
		var policy contract.TrustPolicy
		if err := jsonPolicy(current.Payload, &policy); err != nil {
			return Alarm{}, err
		}
		alarm.Expired = Expired(policy, now) != nil
	}
	glass, ok, err := s.LastGlass()
	if err != nil {
		return Alarm{}, err
	}
	if ok {
		alarm.Glass = &glass
	}
	return alarm, nil
}

// StillTrusted is an earlier policy a release names, kept to what the policy in force still trusts: only the key
// entries the current policy lists unchanged (key id, algorithm, public key, person, scope and presence) and no
// history removed, and only the CI identities it lists unchanged. A key or CI identity removed, demoted or changed
// since never signs under the earlier policy.
func StillTrusted(named contract.TrustPolicy, current Current) contract.TrustPolicy {
	kept := named
	kept.Keys = slices.DeleteFunc(slices.Clone(named.Keys), func(key contract.TrustPolicyKeysItem) bool {
		return !keepsEntry(current.Policy, key) || listsRemoved(contract.TrustPolicy{
			Keys: []contract.TrustPolicyKeysItem{key},
		}, current.Removed)
	})
	kept.CIIdentities = slices.DeleteFunc(slices.Clone(named.CIIdentities),
		func(identity contract.TrustPolicyCIIdentitiesItem) bool {
			return !slices.ContainsFunc(current.Policy.CIIdentities, func(held contract.TrustPolicyCIIdentitiesItem) bool {
				return sameIdentity(held, identity)
			})
		})
	return kept
}

// Pin records the policy a release sequence of an environment is admitted under, the first time it is. Pinning the
// same policy again changes nothing; another policy is ErrPinned.
func (s *Store) Pin(environment string, sequence int64, digest string) error {
	path, err := s.pinPath(environment, sequence)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), folderMode); err != nil {
		return notWritable(filepath.Dir(path), err)
	}
	err = chain.WriteOnce(path, []byte(digest))
	if !errors.Is(err, fs.ErrExist) {
		return err
	}
	pinned, _, err := s.PinnedTo(environment, sequence)
	if err != nil {
		return err
	}
	if pinned != digest {
		return ErrPinned
	}
	return nil
}

// PinnedTo is the digest of the policy a release sequence of an environment was first admitted under, and false when
// it was never admitted.
func (s *Store) PinnedTo(environment string, sequence int64) (string, bool, error) {
	path, err := s.pinPath(environment, sequence)
	if err != nil {
		return "", false, err
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("reading the policy pin of release sequence %d: %w", sequence, err)
	}
	return strings.TrimSpace(string(raw)), true, nil
}

// Admits reports whether a release of an environment and sequence may name a policy (rule 4): the current policy, or
// the earlier one the same release sequence was first admitted under, never any other policy ever accepted.
func (s *Store) Admits(environment string, sequence int64, named string) (bool, error) {
	current, ok, err := s.Current()
	if err != nil || !ok {
		return false, err
	}
	if named == current.Digest {
		return true, nil
	}
	pinned, ok, err := s.PinnedTo(environment, sequence)
	return ok && pinned == named, err
}

func (s *Store) pinPath(environment string, sequence int64) (string, error) {
	if !environmentPattern.MatchString(environment) || sequence < 1 {
		return "", fmt.Errorf("pinning a release: %q sequence %d is not an environment name and release sequence; "+
			"name the environment as the trust policy does", environment, sequence)
	}
	name := environment + "-" + strconv.FormatInt(sequence, 10) + ".pin"
	return filepath.Join(s.dir, pinsFolder, name), nil
}
