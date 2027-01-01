package road

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

type pullRig struct {
	log     bytes.Buffer
	options PullOptions
}

func newPullRig(t *testing.T) *pullRig {
	t.Helper()
	rig := &pullRig{}
	rig.options = PullOptions{
		Policies: policies{digest: policyDigest}, Signers: seams.FakePolicySigners(signedBy(seams.SignerPerson), nil),
		Approved: approved(), Pulled: &Pulled{Dir: t.TempDir()}, Audit: &chain.AuditLog{W: &rig.log},
		Environment: staging, Now: clockNow, Limiter: roomy(),
	}
	return rig
}

// pullDoc is a pull request of a release issued at a time, expiring five minutes later, signed while release 6
// served.
func pullDoc(digest string, issued time.Time) map[string]any {
	return map[string]any{
		keyEnvironment: staging, "release_digest": digest, fieldServing: release(6),
		fieldIssued: issued.UTC().Format(time.RFC3339), fieldExpires: issued.Add(requestLife).UTC().Format(time.RFC3339),
		"policy_digest": policyDigest, fieldContract: "1",
	}
}

func (rig *pullRig) put(t *testing.T, digest string, doc map[string]any) sent {
	t.Helper()
	bundle := bundleOf(envelope(t, dsse.PayloadTypePullRequest, doc))
	return send(t, NewPullHandler(rig.options), http.MethodPut, "/_baori/v1/releases/"+digest+"/pull", bundleType,
		bundle)
}

// @obligation EF-14 AC-21 AC-41
// EF-14: a pull signed by a listed person presence key is stored (201 with pulled_at and the pull digest), survives a
// restart (a new store on the same folder answers 200 already pulled with the first mark), writes one audit record
// with the signer key, the request digest and the time, and the approved listing marks the release pulled.
func TestEF14PersonSignedPullIsStoredAndSurvivesARestart(t *testing.T) {
	rig := newPullRig(t)
	got := rig.put(t, release(4), pullDoc(release(4), now))
	got.is(t, http.StatusCreated, "")
	pullDigest, _ := got.body["pull_request_digest"].(string)
	if got.body["pulled_at"] != "2026-12-01T12:00:00Z" || !strings.HasPrefix(pullDigest, "sha256:") ||
		got.header.Get(PolicyDigestHeader) != policyDigest {
		t.Fatalf("got %v, want the pulled mark", got.body)
	}
	oneRecord(t, &rig.log, eventPullAccepted, pullDigest)
	dir := rig.options.Pulled.Dir
	rig.options.Pulled = &Pulled{Dir: dir}
	rig.options.Now = func() time.Time { return now.Add(time.Minute) }
	again := rig.put(t, release(4), pullDoc(release(4), now))
	again.is(t, http.StatusOK, "")
	if again.body["already_pulled"] != true || again.body["pull_request_digest"] != pullDigest ||
		len(auditLines(t, &rig.log)) != 1 {
		t.Fatalf("got %v, want the first mark kept", again.body)
	}
	onlyMarked(t, dir, release(4), pullDigest)
}

// onlyMarked checks the approved listing marks one release pulled, with its time and pull digest, and no other.
func onlyMarked(t *testing.T, dir, digest, pullDigest string) {
	t.Helper()
	listing := NewApprovedHandler(ApprovedOptions{
		Policies: policies{digest: policyDigest}, Approved: approved(), Pulled: &Pulled{Dir: dir}, Now: clockNow,
		Limiter: roomy(),
	})
	list, _ := send(t, listing, http.MethodGet, "/_baori/v1/environments/"+staging+"/approved", "", nil).
		body["releases"].([]any)
	for _, item := range list {
		one, _ := item.(map[string]any)
		marked := one["pull_request_digest"] == pullDigest && one["pulled_at"] == "2026-12-01T12:00:00Z"
		if (one[keyRelease] == digest) != marked {
			t.Fatalf("got %v, want only release 4 marked pulled", one)
		}
	}
}

// @obligation EF-14 AC-22
// EF-14: pulling the release serving now is refused with pull-serving-release and the sentence to roll back or
// release first; a pulled release cannot be un-pulled, so it stays pulled when it leaves the last five approved.
func TestEF14PullOfTheServingReleaseIsRefusedAndPulledIsFinal(t *testing.T) {
	rig := newPullRig(t)
	got := rig.put(t, release(6), pullDoc(release(6), now))
	got.is(t, http.StatusConflict, chain.CodePullServingRelease)
	if got.body["sentence"] != chain.Sentence(chain.CodePullServingRelease) {
		t.Fatalf("got %v, want the roll back or release sentence", got.body)
	}
	rig.put(t, release(2), pullDoc(release(2), now)).is(t, http.StatusCreated, "")
	newer := approved()
	newer.Releases = newer.Releases[2:]
	rig.options.Approved = newer
	rig.put(t, release(2), pullDoc(release(2), now)).is(t, http.StatusOK, "")
	if _, pulled, err := (&Pulled{Dir: rig.options.Pulled.Dir}).Of(staging, release(2)); err != nil || !pulled {
		t.Fatalf("got %v %v, want release 2 still pulled", pulled, err)
	}
}

type pullRefusal struct {
	name   string
	edit   func(*pullRig)
	digest string
	doc    map[string]any
	status int
	code   string
}

func pullRefusals() []pullRefusal {
	signer := func(by seams.SignedBy, err error) func(*pullRig) {
		return func(r *pullRig) { r.options.Signers = seams.FakePolicySigners(by, err) }
	}
	policy := pullDoc(release(4), now)
	policy["policy_digest"] = release(8)
	other := pullDoc(release(4), now)
	other[keyEnvironment] = "qa"
	return []pullRefusal{
		{name: "test key", edit: signer(signedBy(seams.SignerTestKey), nil), status: 403, code: chain.CodePullNotPerson},
		{name: "ci", edit: signer(signedBy(seams.SignerCI), nil), status: 403, code: chain.CodePullNotPerson},
		{
			name: "outside the policy", edit: signer(seams.SignedBy{}, chain.Refuse(chain.CodeSignerNotTrusted)),
			status: 403, code: chain.CodePullNotPerson,
		},
		{
			name: "never approved", digest: release(9), doc: pullDoc(release(9), now), status: 409,
			code: chain.CodePullUnknownRelease,
		},
		{
			name: "older than the last five", digest: release(1), doc: pullDoc(release(1), now), status: 409,
			code: chain.CodePullUnknownRelease,
		},
		{name: "other environment", doc: other, status: 409, code: chain.CodePullUnknownRelease},
		{name: "bad path digest", digest: "sha256:nope", status: 409, code: chain.CodePullUnknownRelease},
		{name: "policy changed", doc: policy, status: 409, code: chain.CodePullPolicyChanged},
		{name: "other release in the body", doc: pullDoc(release(5), now), status: 400, code: chain.CodeBadBundle},
		{
			name: "approved unreadable", edit: func(r *pullRig) { r.options.Approved = failingApproved{} },
			status: 500, code: chain.CodeStateNotWritable,
		},
		{
			name: "pulled unreadable", edit: func(r *pullRig) { r.options.Pulled = &Pulled{Dir: unwritable} },
			status: 500, code: chain.CodeStateNotWritable,
		},
	}
}

// @obligation EF-14 AC-21
// EF-14: unsigned, test-key, CI and outside-policy pulls are refused with pull-not-person; an unknown release, an old
// policy and a body naming another release are refused with their codes, and nothing is pulled.
func TestEF14PullOutsideTheRulesIsRefused(t *testing.T) {
	for _, c := range pullRefusals() {
		t.Run(c.name, func(t *testing.T) {
			rig := newPullRig(t)
			if c.edit != nil {
				c.edit(rig)
			}
			digest, doc := c.digest, c.doc
			if digest == "" {
				digest = release(4)
			}
			if doc == nil {
				doc = pullDoc(release(4), now)
			}
			rig.put(t, digest, doc).is(t, c.status, c.code)
			if rig.log.Len() != 0 {
				t.Fatal("a refused pull was audited")
			}
		})
	}
	rig := newPullRig(t)
	h := NewPullHandler(rig.options)
	path := "/_baori/v1/releases/" + release(4) + "/pull"
	good := bundleOf(envelope(t, dsse.PayloadTypePullRequest, pullDoc(release(4), now)))
	send(t, h, http.MethodPut, path, "application/json", good).is(t, 400, chain.CodeWrongMediaType)
	send(t, h, http.MethodPut, path, bundleType, []byte("{}")).is(t, 400, chain.CodeBadBundle)
	otherType := bundleOf(envelope(t, dsse.PayloadTypeRollbackRequest, pullDoc(release(4), now)))
	send(t, h, http.MethodPut, path, bundleType, otherType).is(t, 400, chain.CodeBadBundle)
	send(t, h, http.MethodPut, path, bundleType, bytes.Repeat([]byte("a"), int(chain.PullMaxBody)+1)).is(t, 413,
		chain.CodeBodyTooLarge)
	rig.options.Pulled = &Pulled{Dir: unwritable + "x"}
	rig.options.Pulled.held = map[string]PulledMark{}
	rig.put(t, release(4), pullDoc(release(4), now)).is(t, 500, chain.CodeStateNotWritable)
}

// @obligation EF-14 AC-23
// EF-14: with an injected clock a pull one second before expires_at, at it and one second after (inside the 5 s
// skew) is accepted; one read more than 5 s after expires_at or living more than 300 s is refused with pull-expired.
func TestEF14PullExpiresAtTheEdges(t *testing.T) {
	issued := now.Add(-requestLife)
	for _, at := range []time.Duration{-time.Second, 0, time.Second} {
		rig := newPullRig(t)
		rig.options.Now = func() time.Time { return now.Add(at) }
		rig.put(t, release(4), pullDoc(release(4), issued)).is(t, http.StatusCreated, "")
	}
	rig := newPullRig(t)
	rig.put(t, release(4), pullDoc(release(4), issued.Add(-RequestSkew-time.Second))).is(t, 409, chain.CodePullExpired)
	long := pullDoc(release(4), now)
	long[fieldExpires] = now.Add(requestLife + time.Second).UTC().Format(time.RFC3339)
	rig.put(t, release(4), long).is(t, 409, chain.CodePullExpired)
	if InWindow("2026-12-01T12:00:00Z", "soon", now) || InWindow("then", "2026-12-01T12:00:00Z", now) {
		t.Fatal("an unreadable time was in the window")
	}
}

// AC-106: a pull is told to the guards that hold runs of the release, with who pulled it. One that could not be told
// keeps the mark and answers state-not-writable, and the same request sent again tells it.
//
// @obligation AC-106
func TestAC106APullIsToldToTheGuardsAndAgainWhenOneCouldNotBeReached(t *testing.T) {
	rig := newPullRig(t)
	told, away := []string{}, errors.New("the guard is away")
	rig.options.Tell = func(_ context.Context, environment, digest, person string) error {
		told = append(told, environment+" "+digest+" "+person)
		return away
	}
	rig.put(t, release(4), pullDoc(release(4), now)).is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)
	away = nil
	rig.put(t, release(4), pullDoc(release(4), now)).is(t, http.StatusOK, "")
	want := staging + " " + release(4) + " " + strings.Join(signedBy(seams.SignerPerson).Persons, ", ")
	if len(told) != 2 || told[0] != want || told[1] != want {
		t.Fatalf("the guards were told %v, want %q twice", told, want)
	}
}
