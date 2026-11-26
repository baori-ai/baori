// Package policyfeed is the connector-to-guard policy feed on the shared volume (FR-13, HT-6), an internal format that
// is never in packages/contract. The connector writes policy-feed.json (path from BAORI_POLICY_FEED) whenever it
// accepts a trust policy or a people document: the signed policy as accepted and the signed people document of each
// environment. The guard reads it and trusts nothing unsigned in it: it re-checks the policy's signatures, digest and
// sequence and each people document's digest and signer before it derives reach, calls, limits, max_runs_per_day or
// real_copy systems. The guard writes its counts file back (BAORI_GUARD_COUNTS): counts alone, never a name. Both files
// are written whole through a temporary file and a rename, mode 0600, and a reader refuses one that is not 0600 or
// not owned by its own uid.
package policyfeed

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// Version is the version of the feed and counts formats.
const Version = 1

// The file mode both files are written with and must have when read, and the most bytes a reader takes.
const (
	fileMode       = 0o600
	maxFeedBytes   = 8 << 20
	maxCountsBytes = 1 << 20
	clockSkew      = 5 * time.Minute
)

// The states of a test environment's run ceiling in the counts file.
const (
	StateOK      = "ok"
	StateWarning = "warning"
	StatePaused  = "paused"
)

// The refusals of a feed or counts file. Each leaves the guard closed: no named person reached, no calls.
var (
	ErrNotPrivate = errors.New("policy feed: the file is not mode 0600, not a plain file, or not owned by this uid")
	ErrVersion    = errors.New("policy feed: the file is of another version")
	ErrUnsigned   = errors.New("policy feed: the policy does not verify under its own keys")
	ErrDigest     = errors.New("policy feed: the policy digest or sequence differs from the signed policy")
	ErrOlder      = errors.New("policy feed: the feed is older than the one held")
	ErrPeople     = errors.New("policy feed: a people document is not the one the policy names or not signed by it")
	ErrCounts     = errors.New("policy feed: the counts file is out of its shape")
)

// Feed is the policy feed the connector writes.
type Feed struct {
	Version        int               `json:"version"`
	PolicyDigest   string            `json:"policy_digest"`
	PolicySequence int64             `json:"policy_sequence"`
	FeedSequence   int64             `json:"feed_sequence"`
	WrittenAt      time.Time         `json:"written_at"`
	PolicyBundle   []byte            `json:"policy_bundle"` // the signed trust policy, as accepted
	People         map[string][]byte `json:"people"`        // environment -> signed people-document bundle
}

// Verified is a feed the guard re-checked: the policy, its digest and sequence, the feed sequence and the addresses
// of each environment's current people document. An environment with no verified people document reaches no named
// person.
type Verified struct {
	Policy       contract.TrustPolicy
	Digest       string
	Sequence     int64
	FeedSequence int64
	People       map[string][]string // environment -> addresses of the current people document
}

// EnvCounts are the guard's counts of one test environment.
type EnvCounts struct {
	HeldToday    int            `json:"held_today"`
	RunsToday    int            `json:"runs_today"`
	Ceiling      int            `json:"ceiling"`
	State        string         `json:"state"`         // ok | warning | paused
	FirstContact map[string]int `json:"first_contact"` // opaque connection id -> held count
}

// Counts is the counts file the guard writes for the connector.
type Counts struct {
	Version      int                  `json:"version"`
	WrittenAt    time.Time            `json:"written_at"`
	Environments map[string]EnvCounts `json:"environments"`
}

// Write writes the feed whole: a temporary file in the same folder, mode 0600, synced, then renamed over the path.
func Write(path string, f Feed) error {
	return writeJSON(path, f)
}

// Read reads a feed the connector wrote, refusing a file that is not a plain 0600 file owned by this uid, one over
// the size limit and one that does not decode. It verifies nothing: Verify does.
func Read(path string) (Feed, error) {
	var f Feed
	if err := readJSON(path, maxFeedBytes, &f); err != nil {
		return Feed{}, err
	}
	return f, nil
}

// Verify re-checks a feed before the guard uses it: its version, the policy bundle verifying under the keys the
// policy itself lists, the digest and sequence equal to the signed policy's, a policy and feed sequence not below the
// held ones (the same policy sequence must be the same digest), a write time not ahead of now, and each people
// document signed by a key of the policy, its digest equal to the environment's reach.people_document and its
// environment the one it is filed under.
func Verify(f Feed, held *Verified, now seams.Now) (Verified, error) {
	if f.Version != Version {
		return Verified{}, ErrVersion
	}
	policy, digest, err := verifyPolicy(f.PolicyBundle)
	if err != nil {
		return Verified{}, err
	}
	if digest != f.PolicyDigest || policy.Sequence != f.PolicySequence {
		return Verified{}, ErrDigest
	}
	if f.WrittenAt.After(now().Add(clockSkew)) || older(f, digest, held) {
		return Verified{}, ErrOlder
	}
	people, err := verifyPeople(policy, f.People)
	if err != nil {
		return Verified{}, err
	}
	return Verified{
		Policy: policy, Digest: digest, Sequence: policy.Sequence, FeedSequence: f.FeedSequence, People: people,
	}, nil
}

// Load reads and verifies the feed at path against the one held and logs the digest it accepts. Any refusal is
// logged with its reason and gives the closed feed, false: the guard then reaches no named person and allows no
// calls until a feed verifies.
func Load(path string, held *Verified, now seams.Now) (Verified, bool) {
	f, err := Read(path)
	if err == nil {
		var verified Verified
		if verified, err = Verify(f, held, now); err == nil {
			slog.Info("the guard accepted the policy feed", "policy_digest", verified.Digest,
				"policy_sequence", verified.Sequence, "feed_sequence", verified.FeedSequence)
			return verified, true
		}
	}
	slog.Warn("the guard refused the policy feed and reaches no named person and allows no calls; "+
		"send the trust policy to the server again", "error", err)
	return Verified{}, false
}

// WriteCounts writes the guard's counts file whole, mode 0600.
func WriteCounts(path string, c Counts) error {
	return writeJSON(path, c)
}

// ReadCounts reads the guard's counts file, refusing a file that is not a plain 0600 file owned by this uid, one of
// another version, and one with a negative count, a ceiling over 1000 or a state off its closed set.
func ReadCounts(path string) (Counts, error) {
	var c Counts
	if err := readJSON(path, maxCountsBytes, &c); err != nil {
		return Counts{}, err
	}
	if c.Version != Version {
		return Counts{}, ErrVersion
	}
	for _, env := range c.Environments {
		if !env.valid() {
			return Counts{}, ErrCounts
		}
	}
	return c, nil
}

func (e EnvCounts) valid() bool {
	if e.HeldToday < 0 || e.RunsToday < 0 || e.Ceiling < 0 || e.Ceiling > 1000 {
		return false
	}
	if e.State != StateOK && e.State != StateWarning && e.State != StatePaused {
		return false
	}
	for _, held := range e.FirstContact {
		if held < 0 {
			return false
		}
	}
	return true
}

// older reports whether a feed is behind the one held: a lower policy or feed sequence, or the same policy sequence
// under another digest.
func older(f Feed, digest string, held *Verified) bool {
	if held == nil {
		return false
	}
	return f.PolicySequence < held.Sequence || f.FeedSequence < held.FeedSequence ||
		(f.PolicySequence == held.Sequence && digest != held.Digest)
}

// verifyPolicy reads the trust policy out of its bundle and verifies the bundle under the keys it lists, of either
// scope, as the policy route verified it when it was accepted.
func verifyPolicy(bundle []byte) (contract.TrustPolicy, string, error) {
	env, err := dsse.EnvelopeOfBundle(bundle)
	if err != nil || env.PayloadType != string(dsse.PayloadTypeTrustPolicy) {
		return contract.TrustPolicy{}, "", ErrUnsigned
	}
	claimed, ok := dsse.StrictBase64(env.Payload)
	var policy contract.TrustPolicy
	if !ok || json.Unmarshal(claimed, &policy) != nil {
		return contract.TrustPolicy{}, "", ErrUnsigned
	}
	payload, err := verifiedUnder(policy, bundle, dsse.PayloadTypeTrustPolicy)
	if err != nil {
		return contract.TrustPolicy{}, "", err
	}
	return policy, chain.DigestOf(payload), nil
}

// verifyPeople verifies each people document under the policy's keys and checks it is the one the environment's
// reach names.
func verifyPeople(policy contract.TrustPolicy, bundles map[string][]byte) (map[string][]string, error) {
	people := make(map[string][]string, len(bundles))
	for environment, bundle := range bundles {
		named, ok := policy.Environments[environment]
		if !ok {
			return nil, ErrPeople
		}
		payload, err := verifiedUnder(policy, bundle, dsse.PayloadTypePeopleDocument)
		if err != nil || chain.DigestOf(payload) != string(named.Reach.PeopleDocument) {
			return nil, ErrPeople
		}
		var doc contract.PeopleDocument
		if err := json.Unmarshal(payload, &doc); err != nil || doc.Environment != environment {
			return nil, ErrPeople
		}
		people[environment] = doc.People
	}
	return people, nil
}

// verifiedUnder verifies a bundle of a payload type under every key a policy lists, of either scope, and gives the
// payload when at least one signature verified and none by a listed key failed.
func verifiedUnder(policy contract.TrustPolicy, bundle []byte, pt dsse.PayloadType) ([]byte, error) {
	var payload []byte
	for _, scope := range []string{chain.ScopeStrict, chain.ScopeTest} {
		keys, err := chain.KeySetOf(policy, scope)
		if err != nil {
			return nil, ErrUnsigned
		}
		verified, ids, err := dsse.VerifyBundle(bundle, keys, string(pt))
		var refusal *dsse.Refusal
		if err != nil && (!errors.As(err, &refusal) || refusal.Code != dsse.CodeWrongKey) {
			return nil, ErrUnsigned
		}
		if len(ids) > 0 {
			payload = verified
		}
	}
	if payload == nil {
		return nil, ErrUnsigned
	}
	return payload, nil
}

// openPrivate opens a plain file, never a symlink, that is mode 0600 and owned by this uid.
func openPrivate(path string) (*os.File, error) {
	link, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	if !link.Mode().IsRegular() {
		return nil, ErrNotPrivate
	}
	file, err := os.Open(path) //nolint:gosec // the path is the operator's own BAORI_POLICY_FEED or BAORI_GUARD_COUNTS
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != fileMode || !ownedByUs(info) {
		_ = file.Close()
		return nil, ErrNotPrivate
	}
	return file, nil
}

func writeJSON(path string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encoding %s: %w", filepath.Base(path), err)
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	defer func() { _ = os.Remove(temporary.Name()) }()
	_, err = temporary.Write(raw)
	if err == nil {
		err = temporary.Chmod(fileMode)
	}
	if err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temporary.Name(), path)
	}
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

// readJSON reads a plain 0600 file this uid owns, at most limit bytes, into value.
func readJSON(path string, limit int64, value any) error {
	file, err := openPrivate(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	if int64(len(raw)) > limit {
		return fmt.Errorf("reading %s: the file is over %d bytes", path, limit)
	}
	if err := json.Unmarshal(raw, value); err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	return nil
}
