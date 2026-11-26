package policy

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The policy store's layout on the state volume: policies/<sequence>-<hex>.json with its bundle beside it as
// <sequence>-<hex>.sigstore.json, where hex is the digest of the payload without its sha256: prefix.
const (
	policiesFolder = "policies"
	payloadSuffix  = ".json"
	bundleSuffix   = ".sigstore.json"
	digestPrefix   = "sha256:"
	folderMode     = 0o700
	fileMode       = 0o600
	lockName       = ".append.lock"
)

// ErrRewrite marks a write under a name the store already holds with other bytes: an accepted policy is never
// rewritten and the chain never forks.
var ErrRewrite = errors.New(
	"the policy store already holds other bytes under this name; accepted policies are never rewritten, " +
		"so send a new policy with the next sequence instead")

// Store keeps the trust policy history on the server's own state volume, append-only and write-once: each accepted
// policy and its bundle are created with O_EXCL and never changed. It is the chain.PolicyStore of the connector.
type Store struct {
	dir string
	mu  sync.Mutex
}

var _ chain.PolicyStore = (*Store)(nil)

// OpenStore opens the policies folder under the connector's state folder, creating it, and refuses with
// state-not-writable when the folder cannot be written.
func OpenStore(stateDir string) (*Store, error) {
	dir := filepath.Join(stateDir, policiesFolder)
	if err := os.MkdirAll(dir, folderMode); err != nil {
		return nil, notWritable(dir, err)
	}
	probe, err := os.CreateTemp(dir, ".probe-*")
	if err != nil {
		return nil, notWritable(dir, err)
	}
	if err := errors.Join(probe.Close(), os.Remove(probe.Name())); err != nil {
		return nil, notWritable(dir, err)
	}
	return &Store{dir: dir}, nil
}

func notWritable(dir string, cause error) error {
	return fmt.Errorf("the policy folder %s is not writable (%w); give the connector's user write access to "+
		"BAORI_CONNECTOR_DIR and start it again: %w", dir, cause, chain.Refuse(chain.CodeStateNotWritable))
}

// Current is the policy in force, the last one appended, and false before the first.
func (s *Store) Current() (chain.Signed, bool, error) {
	history, err := s.History()
	if err != nil || len(history) == 0 {
		return chain.Signed{}, false, err
	}
	return history[len(history)-1], true, nil
}

// Accepted finds a policy accepted at any time by the digest of its payload.
func (s *Store) Accepted(digest string) (chain.Signed, bool, error) {
	history, err := s.History()
	if err != nil {
		return chain.Signed{}, false, err
	}
	at := slices.IndexFunc(history, func(signed chain.Signed) bool { return signed.Digest == digest })
	if at < 0 {
		return chain.Signed{}, false, nil
	}
	return history[at], true, nil
}

// History lists every accepted policy, oldest first. Signers is left empty: the store keeps the bundle, not who it
// verified under.
func (s *Store) History() ([]chain.Signed, error) {
	names, err := s.payloadNames()
	if err != nil {
		return nil, err
	}
	history := make([]chain.Signed, 0, len(names))
	for _, name := range names {
		signed, err := s.read(name)
		if err != nil {
			return nil, err
		}
		history = append(history, signed)
	}
	return history, nil
}

// Append adds the next accepted policy: its sequence must be one more than the last (1 for the first), its digest
// must be that of its payload, and a second append of the same digest changes nothing. It holds the store's lock file
// while it reads and writes, so the server and break glass, run as another process on the same state volume, never
// both continue the same policy.
func (s *Store) Append(policy chain.Signed) (err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := chain.Lock(filepath.Join(s.dir, lockName))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	return s.appendLocked(policy)
}

func (s *Store) appendLocked(policy chain.Signed) error {
	if policy.Digest != chain.DigestOf(policy.Payload) {
		return fmt.Errorf("appending policy %s: the digest is not that of its payload: %w", policy.Digest, ErrRewrite)
	}
	if _, ok, err := s.Accepted(policy.Digest); err != nil || ok {
		return err
	}
	sequence, err := s.follows(policy.Payload)
	if err != nil {
		return err
	}
	base := filepath.Join(s.dir, nameOf(sequence, policy.Digest))
	if err := os.Remove(base + bundleSuffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("clearing a bundle an interrupted append left: %w", err)
	}
	if err := writeOnce(base+bundleSuffix, policy.Bundle); err != nil {
		return err
	}
	return writeOnce(base+payloadSuffix, policy.Payload)
}

// follows reads the sequence of a payload and checks it is one more than the last stored, or 1 for the first.
func (s *Store) follows(payload []byte) (int64, error) {
	sequence, err := sequenceOf(payload)
	if err != nil {
		return 0, err
	}
	current, ok, err := s.Current()
	if err != nil {
		return 0, err
	}
	want := int64(1)
	if ok {
		last, err := sequenceOf(current.Payload)
		if err != nil {
			return 0, err
		}
		want = last + 1
	}
	if sequence != want {
		return 0, fmt.Errorf("appending policy sequence %d after %d: %w", sequence, want-1, ErrRewrite)
	}
	return sequence, nil
}

func (s *Store) readFile(name string) ([]byte, error) {
	return os.ReadFile(filepath.Clean(filepath.Join(s.dir, name)))
}

func nameOf(sequence int64, digest string) string {
	return strconv.FormatInt(sequence, 10) + "-" + strings.TrimPrefix(digest, digestPrefix)
}

func sequenceOf(payload []byte) (int64, error) {
	var head struct {
		Sequence int64 `json:"sequence"`
	}
	if err := json.Unmarshal(payload, &head); err != nil || head.Sequence < 1 {
		return 0, ErrNotPolicy
	}
	return head.Sequence, nil
}

// writeOnce creates a file that must not exist, atomically, so an accepted policy is never rewritten.
func writeOnce(path string, data []byte) error {
	err := chain.WriteOnce(path, data)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("writing %s: %w", filepath.Base(path), ErrRewrite)
	}
	return err
}

func (s *Store) payloadNames() ([]string, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, fmt.Errorf("listing the policy folder: %w", err)
	}
	pattern := regexp.MustCompile(`^([1-9][0-9]{0,15})-[0-9a-f]{64}\.json$`)
	var names []string
	for _, entry := range entries {
		if pattern.MatchString(entry.Name()) {
			names = append(names, strings.TrimSuffix(entry.Name(), payloadSuffix))
		}
	}
	slices.SortFunc(names, func(a, b string) int { return cmp.Compare(sequenceIn(a), sequenceIn(b)) })
	for i := 1; i < len(names); i++ {
		if sequenceIn(names[i]) == sequenceIn(names[i-1]) {
			return nil, fmt.Errorf("the policy folder holds two policies with sequence %d, so the chain forked; "+
				"keep the one Egret shows, restore the folder from a backup and start the connector again",
				sequenceIn(names[i]))
		}
	}
	return names, nil
}

// sequenceIn is the sequence a stored name starts with, at most 16 digits as payloadNames matched it.
func sequenceIn(name string) int64 {
	sequence, _ := strconv.ParseInt(name[:strings.IndexByte(name, '-')], 10, 64)
	return sequence
}

func (s *Store) read(name string) (chain.Signed, error) {
	payload, err := s.readFile(name + payloadSuffix)
	if err != nil {
		return chain.Signed{}, fmt.Errorf("reading the stored policy %s: %w", name, err)
	}
	bundle, err := s.readFile(name + bundleSuffix)
	if err != nil {
		return chain.Signed{}, fmt.Errorf("reading the bundle of the stored policy %s: %w", name, err)
	}
	digest := chain.DigestOf(payload)
	if !strings.HasSuffix(name, "-"+strings.TrimPrefix(digest, digestPrefix)) {
		return chain.Signed{}, fmt.Errorf("the stored policy %s does not match its name; restore it from a backup", name)
	}
	return chain.Signed{Digest: digest, Payload: payload, Bundle: bundle}, nil
}
