package policyfeed

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	crand "crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// staging is the one environment of the test policies.
const staging = "staging"

// now is the fixed clock of every test.
func now() time.Time { return time.Date(2026, 11, 26, 9, 30, 0, 0, time.UTC) }

type testKey struct {
	id      string
	private *ecdsa.PrivateKey
	spki    string
}

func newKey(t *testing.T) testKey {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), crand.Reader)
	failIf(t, err != nil, "%v", err)
	der, err := x509.MarshalPKIXPublicKey(private.Public())
	failIf(t, err != nil, "%v", err)
	return testKey{id: chain.DigestOf(der), private: private, spki: base64.StdEncoding.EncodeToString(der)}
}

func bundleOf(t *testing.T, pt dsse.PayloadType, payload []byte, keys ...testKey) []byte {
	t.Helper()
	env := dsse.Envelope{PayloadType: string(pt), Payload: base64.StdEncoding.EncodeToString(payload)}
	digest := sha256.Sum256(dsse.PAE(string(pt), payload))
	for _, key := range keys {
		sig, err := ecdsa.SignASN1(crand.Reader, key.private, digest[:])
		failIf(t, err != nil, "%v", err)
		env.Signatures = append(env.Signatures,
			dsse.Signature{KeyID: key.id, Sig: base64.StdEncoding.EncodeToString(sig)})
	}
	raw, err := json.Marshal(map[string]any{"mediaType": dsse.BundleMediaType, "dsseEnvelope": env})
	failIf(t, err != nil, "%v", err)
	return raw
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	failIf(t, err != nil, "%v", err)
	return raw
}

// world is one signed policy with a staging people document, and the feed that carries both.
type world struct {
	key        testKey
	policy     contract.TrustPolicy
	people     []byte
	peopleBody []byte
	feed       Feed
}

func newWorld(t *testing.T, sequence int64) world {
	t.Helper()
	key := newKey(t)
	doc := contract.PeopleDocument{
		ContractVersion: "1", Environment: staging, IssuedAt: "2026-11-26T09:00:00Z",
		People: []string{"qa@example.test", "+31600000000"}, Project: "P-01M8A2B3C4D5E6F7G8H9J0K1M2",
	}
	peopleBody := mustJSON(t, doc)
	policy := contract.TrustPolicy{
		DocType: "baori.trust-policy", SchemaVersion: "1.0.0", Project: "P-01M8A2B3C4D5E6F7G8H9J0K1M2",
		Sequence: sequence, CreatedAt: "2026-11-26T09:00:00Z", ExpiresAt: "2027-11-26T09:00:00Z",
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{staging: {
			Rules: "test", MaxRunsPerDay: 100, Reach: contract.TrustPolicyEnvironmentsValueReach{
				PeopleDocument: contract.Digest(chain.DigestOf(peopleBody)), Domains: []string{"example.test"},
			},
		}},
		Keys: []contract.TrustPolicyKeysItem{{
			Algorithm: "ecdsa-p256-sha256", KeyID: contract.Digest(key.id), PublicKey: key.spki,
			Person: "01J8A2B3C4D5E6F7G8H9J0K1M2", Presence: true, Scope: []string{chain.ScopeTest, chain.ScopeStrict},
		}},
	}
	payload := mustJSON(t, policy)
	w := world{key: key, policy: policy, peopleBody: peopleBody}
	w.people = bundleOf(t, dsse.PayloadTypePeopleDocument, peopleBody, key)
	w.feed = Feed{
		Version: Version, PolicyDigest: chain.DigestOf(payload), PolicySequence: sequence, FeedSequence: 4,
		WrittenAt: now(), PolicyBundle: bundleOf(t, dsse.PayloadTypeTrustPolicy, payload, key),
		People: map[string][]byte{staging: w.people},
	}
	return w
}

// @obligation UE-07
// @obligation AC-12
// TestUE07TheFeedRoundTripsAtMode0600 proves a feed written and read back is the same feed, written whole at mode
// 0600 with no temporary file left, and verifies into the policy and the people of its people document.
func TestUE07TheFeedRoundTripsAtMode0600(t *testing.T) {
	w := newWorld(t, 3)
	path := filepath.Join(t.TempDir(), "policy-feed.json")
	failIf(t, Write(path, w.feed) != nil, "got the feed not written")
	info, err := os.Stat(path)
	failIf(t, err != nil || info.Mode().Perm() != 0o600, "got %v, %v, want mode 0600", info, err)
	entries, _ := os.ReadDir(filepath.Dir(path))
	failIf(t, len(entries) != 1, "got %d files, want the feed alone", len(entries))
	read, err := Read(path)
	failIf(t, err != nil || read.PolicyDigest != w.feed.PolicyDigest || !bytes.Equal(read.People[staging], w.people),
		"got %+v, %v, want the feed back", read, err)
	verified, err := Verify(read, nil, now)
	failIf(t, err != nil || verified.Digest != w.feed.PolicyDigest, "got %+v, %v, want it verified", verified, err)
	failIf(t, verified.Sequence != 3 || verified.FeedSequence != 4, "got sequences %d and %d, want 3 and 4",
		verified.Sequence, verified.FeedSequence)
	failIf(t, len(verified.People[staging]) != 2 || verified.Policy.Environments[staging].MaxRunsPerDay != 100,
		"got %+v, want the verified policy and people", verified)
}

// @obligation UE-07
// @obligation AC-12
// TestUE07AFileNotPrivateIsRefused proves a feed that is not mode 0600, a symlink, a folder, a missing file, one over
// the size limit and one that does not decode are each refused.
func TestUE07AFileNotPrivateIsRefused(t *testing.T) {
	w := newWorld(t, 3)
	dir := t.TempDir()
	path := filepath.Join(dir, "policy-feed.json")
	failIf(t, Write(path, w.feed) != nil, "got the feed not written")
	failIf(t, os.Chmod(path, 0o644) != nil, "got the mode not changed") //nolint:gosec // the mode the reader refuses
	link := filepath.Join(dir, "link.json")
	failIf(t, os.Symlink(path, link) != nil, "got no symlink made")
	big := filepath.Join(dir, "big.json")
	failIf(t, os.WriteFile(big, bytes.Repeat([]byte(" "), maxFeedBytes+1), 0o600) != nil, "got no big file")
	broken := filepath.Join(dir, "broken.json")
	failIf(t, os.WriteFile(broken, []byte("{"), 0o600) != nil, "got no broken file")
	for name, c := range map[string]struct {
		path string
		want error
	}{
		"mode 0644": {path, ErrNotPrivate}, "a symlink": {link, ErrNotPrivate}, "a folder": {dir, ErrNotPrivate},
		"a missing file":        {filepath.Join(dir, "missing.json"), os.ErrNotExist},
		"a file over the limit": {big, nil}, "a file that does not decode": {broken, nil},
	} {
		_, err := Read(c.path)
		failIf(t, err == nil || (c.want != nil && !errors.Is(err, c.want)), "%s: got %v, want %v", name, err, c.want)
	}
}

// @obligation UE-07
// TestUE07AFeedThatCannotBeWrittenIsAnError proves a feed is not written into a missing folder or when it does not
// encode, and nothing is left behind.
func TestUE07AFeedThatCannotBeWrittenIsAnError(t *testing.T) {
	dir := t.TempDir()
	failIf(t, Write(filepath.Join(dir, "no-folder", "feed.json"), newWorld(t, 3).feed) == nil,
		"got a feed written into a missing folder")
	future := Feed{WrittenAt: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}
	failIf(t, Write(filepath.Join(dir, "feed.json"), future) == nil, "got a feed that does not encode written")
	entries, _ := os.ReadDir(dir)
	failIf(t, len(entries) != 0, "got %d files left behind, want none", len(entries))
}

// @obligation UE-07
// TestUE07AFeedThatDoesNotVerifyIsRefused proves an unsigned policy, a policy signed by an outside key, a digest or
// sequence that differs, another version, an older policy or feed than the one held, a feed written in the future
// and each wrong people document are refused.
func TestUE07AFeedThatDoesNotVerifyIsRefused(t *testing.T) {
	w := newWorld(t, 3)
	held := &Verified{Digest: w.feed.PolicyDigest, Sequence: 3, FeedSequence: 4}
	later := &Verified{Digest: held.Digest, Sequence: 3, FeedSequence: 5}
	outsider := newKey(t)
	payload := mustJSON(t, w.policy)
	cases := map[string]struct {
		change func(*Feed)
		held   *Verified
		want   error
	}{
		"another version": {func(f *Feed) { f.Version = 2 }, nil, ErrVersion},
		"not a bundle":    {func(f *Feed) { f.PolicyBundle = []byte("{}") }, nil, ErrUnsigned},
		"a people bundle": {func(f *Feed) { f.PolicyBundle = w.people }, nil, ErrUnsigned},
		"signed by an outsider": {func(f *Feed) {
			f.PolicyBundle = bundleOf(t, dsse.PayloadTypeTrustPolicy, payload, outsider)
		}, nil, ErrUnsigned},
		"another digest":                 {func(f *Feed) { f.PolicyDigest = chain.DigestOf([]byte("x")) }, nil, ErrDigest},
		"another sequence":               {func(f *Feed) { f.PolicySequence = 4 }, nil, ErrDigest},
		"an older policy":                {func(*Feed) {}, &Verified{Sequence: 4}, ErrOlder},
		"an older feed":                  {func(*Feed) {}, later, ErrOlder},
		"another digest at the sequence": {func(*Feed) {}, &Verified{Digest: "sha256:x", Sequence: 3}, ErrOlder},
		"written in the future":          {func(f *Feed) { f.WrittenAt = now().Add(time.Hour) }, nil, ErrOlder},
		"people of an unknown environment": {func(f *Feed) {
			f.People = map[string][]byte{"qa": w.people}
		}, nil, ErrPeople},
		"people the policy does not name": {func(f *Feed) {
			f.People = map[string][]byte{staging: bundleOf(t, dsse.PayloadTypePeopleDocument, []byte(`{}`), w.key)}
		}, nil, ErrPeople},
		"people signed by an outsider": {func(f *Feed) {
			f.People = map[string][]byte{staging: bundleOf(t, dsse.PayloadTypePeopleDocument, w.peopleBody, outsider)}
		}, nil, ErrPeople},
	}
	for name, c := range cases {
		f := w.feed
		c.change(&f)
		_, err := Verify(f, c.held, now)
		failIf(t, !errors.Is(err, c.want), "%s: got %v, want %v", name, err, c.want)
	}
	_, err := Verify(w.feed, held, now)
	failIf(t, err != nil, "got %v for the held feed again, want it verified", err)
}

// @obligation UE-07
// TestUE07PeopleOfAnotherEnvironmentAreRefused proves a people document filed under an environment it does not name
// is refused, and an environment with no people document reaches no named person.
func TestUE07PeopleOfAnotherEnvironmentAreRefused(t *testing.T) {
	w := newWorld(t, 3)
	var doc contract.PeopleDocument
	if err := json.Unmarshal(w.peopleBody, &doc); err != nil {
		t.Fatal(err)
	}
	doc.Environment = "qa"
	body := mustJSON(t, doc)
	w.policy.Environments[staging] = contract.TrustPolicyEnvironmentsValue{
		Rules: "test",
		Reach: contract.TrustPolicyEnvironmentsValueReach{PeopleDocument: contract.Digest(chain.DigestOf(body))},
	}
	payload := mustJSON(t, w.policy)
	f := w.feed
	f.PolicyBundle, f.PolicyDigest = bundleOf(t, dsse.PayloadTypeTrustPolicy, payload, w.key), chain.DigestOf(payload)
	f.People = map[string][]byte{staging: bundleOf(t, dsse.PayloadTypePeopleDocument, body, w.key)}
	if _, err := Verify(f, nil, now); !errors.Is(err, ErrPeople) {
		t.Fatalf("got %v, want ErrPeople", err)
	}
	f.People = nil
	verified, err := Verify(f, nil, now)
	failIf(t, err != nil || len(verified.People[staging]) != 0, "got %+v, %v, want no named person", verified.People,
		err)
}

// @obligation UE-07
// @obligation AC-12
// TestUE07LoadLogsTheAcceptedDigestAndFailsClosed proves Load logs the digest of a feed it accepts, and a feed it
// refuses gives the closed feed: no policy, no people, no calls.
func TestUE07LoadLogsTheAcceptedDigestAndFailsClosed(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	w := newWorld(t, 3)
	path := filepath.Join(t.TempDir(), "policy-feed.json")
	if err := Write(path, w.feed); err != nil {
		t.Fatal(err)
	}
	verified, ok := Load(path, nil, now)
	failIf(t, !ok || verified.Digest != w.feed.PolicyDigest || !strings.Contains(logs.String(), w.feed.PolicyDigest),
		"got %+v, %v, logs %s, want the feed accepted and its digest logged", verified, ok, logs.String())
	failIf(t, strings.Contains(logs.String(), "qa@example.test"), "got an address in the log")
	closed, ok := Load(path, &Verified{Sequence: 9}, now)
	failIf(t, ok || closed.Digest != "" || len(closed.People) != 0 || len(closed.Policy.Calls) != 0,
		"got %+v, %v, want the closed feed", closed, ok)
	if _, ok := Load(filepath.Join(t.TempDir(), "missing"), nil, now); ok {
		t.Fatal("got a missing feed loaded")
	}
}

// @obligation UE-07
// TestUE07CountsRoundTripAndKeepTheirShape proves the guard's counts file round-trips at 0600 with counts alone, and a
// count file of another version, with a negative count, a ceiling over 1000 or a state off the list is refused.
func TestUE07CountsRoundTripAndKeepTheirShape(t *testing.T) {
	path := filepath.Join(t.TempDir(), "counts.json")
	counts := Counts{Version: Version, WrittenAt: now(), Environments: map[string]EnvCounts{
		staging: {
			HeldToday: 2, RunsToday: 80, Ceiling: 100, State: StateWarning,
			FirstContact: map[string]int{"c1": 1},
		},
	}}
	if err := WriteCounts(path, counts); err != nil {
		t.Fatal(err)
	}
	read, err := ReadCounts(path)
	failIf(t, err != nil || read.Environments[staging].FirstContact["c1"] != 1 ||
		read.Environments[staging].State != "warning", "got %+v, %v, want the counts back", read, err)
	bad := map[string]func(*Counts){
		"another version":  func(c *Counts) { c.Version = 0 },
		"a negative count": func(c *Counts) { c.Environments[staging] = EnvCounts{HeldToday: -1, State: StateOK} },
		"a ceiling over 1000": func(c *Counts) {
			c.Environments[staging] = EnvCounts{Ceiling: 1001, State: StateOK}
		},
		"a state off the list": func(c *Counts) { c.Environments[staging] = EnvCounts{State: "stopped"} },
		"a negative first contact": func(c *Counts) {
			c.Environments[staging] = EnvCounts{State: StatePaused, FirstContact: map[string]int{"c1": -1}}
		},
	}
	for name, change := range bad {
		c := Counts{Version: Version, Environments: map[string]EnvCounts{}}
		change(&c)
		if err := WriteCounts(path, c); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadCounts(path); err == nil {
			t.Fatalf("got %s read, want it refused", name)
		}
	}
	if err := os.Chmod(path, 0o640); err != nil { //nolint:gosec // the mode the reader refuses
		t.Fatal(err)
	}
	if _, err := ReadCounts(path); !errors.Is(err, ErrNotPrivate) {
		t.Fatalf("got %v, want ErrNotPrivate", err)
	}
}

// failIf fails the test with the message when bad is true.
func failIf(t *testing.T, bad bool, format string, args ...any) {
	t.Helper()
	if bad {
		t.Fatalf(format, args...)
	}
}
