package road

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

func release(n int) string { return fmt.Sprintf("sha256:%064x", n) }

// rerunner is a Rerunner recording what it ran.
type rerunner struct {
	ran     []string
	outcome seams.Outcome
	missing bool
}

func (r *rerunner) Rerun(_ context.Context, environment, digest string) (seams.Outcome, bool) {
	if r.missing {
		return seams.Outcome{}, false
	}
	r.ran = append(r.ran, environment+" "+digest)
	return r.outcome, true
}

type failingApproved struct{}

func (failingApproved) Last(context.Context, string, int) ([]seams.ApprovedRelease, error) {
	return nil, errors.New("disk")
}

// approved holds six releases of staging, sequence 1 to 6; release 6 is serving.
func approved() *seams.FakeApprovedReleases {
	fake := &seams.FakeApprovedReleases{}
	for n := 1; n <= 6; n++ {
		fake.Releases = append(fake.Releases, seams.ApprovedRelease{
			Digest: release(n), Environment: staging, Sequence: int64(n), Serving: n == 6,
			ApprovedAt: now.Add(time.Duration(n-7) * time.Hour),
		})
	}
	return fake
}

type rollbackRig struct {
	rerun   *rerunner
	options RollbackOptions
}

func newRollbackRig(t *testing.T) *rollbackRig {
	t.Helper()
	rig := &rollbackRig{rerun: &rerunner{outcome: seams.Outcome{Stage: seams.StageLive}}}
	rig.options = RollbackOptions{
		Policies: policies{digest: policyDigest}, Signers: seams.FakePolicySigners(signedBy(seams.SignerPerson), nil),
		Approved: approved(), Rerun: rig.rerun, Sequences: &Sequences{}, Progress: &Progress{},
		Environment: staging, Now: clockNow, Limiter: roomy(),
	}
	return rig
}

// rollbackDoc is a rollback request issued at a time, expiring five minutes later, signed while release 6 served.
func rollbackDoc(target string, sequence int64, issued time.Time, policy string) map[string]any {
	return map[string]any{
		keyEnvironment: staging, "target_release_digest": target, fieldSequence: sequence,
		fieldIssued: issued.UTC().Format(time.RFC3339), fieldExpires: issued.Add(requestLife).UTC().Format(time.RFC3339),
		fieldServing: release(6), "policy_digest": policy, fieldContract: "1",
	}
}

func (rig *rollbackRig) put(t *testing.T, doc map[string]any) sent {
	t.Helper()
	bundle := bundleOf(envelope(t, dsse.PayloadTypeRollbackRequest, doc))
	return send(t, NewRollbackHandler(rig.options), http.MethodPut, "/_baori/v1/environments/"+staging+"/rollback",
		bundleType, bundle)
}

// @obligation UE-16
// AC-21: a person-signed rollback naming one of the last five approved releases, older than the one serving, runs it
// again with no rebuild; a repeat naming the serving release answers already running and changes nothing.
func TestUE16APersonSignedRollbackRunsAnEarlierApprovedRelease(t *testing.T) {
	rig := newRollbackRig(t)
	got := rig.put(t, rollbackDoc(release(4), 10, now, policyDigest))
	got.is(t, http.StatusOK, "")
	if len(rig.rerun.ran) != 1 || rig.rerun.ran[0] != staging+" "+release(4) || got.body["stage"] != live ||
		got.header.Get(PolicyDigestHeader) != policyDigest {
		t.Fatalf("got %v and %v, want release 4 run again", rig.rerun.ran, got.body)
	}
	if blocks := rig.options.Progress.Blocks(); len(blocks) != 1 || blocks[0].ReleaseDigest != release(4) {
		t.Fatalf("got %+v, want progress of the rollback", blocks)
	}
	again := rig.put(t, rollbackDoc(release(6), 11, now, policyDigest))
	again.is(t, http.StatusOK, "")
	if again.body["already_running"] != true || len(rig.rerun.ran) != 1 {
		t.Fatalf("got %v, want already running and nothing run", again.body)
	}
}

type rollbackRefusal struct {
	name   string
	edit   func(*rollbackRig)
	doc    map[string]any
	status int
	code   string
}

func rollbackRefusals() []rollbackRefusal {
	return []rollbackRefusal{
		{
			name: "never approved", doc: rollbackDoc(release(9), 10, now, policyDigest), status: http.StatusConflict,
			code: chain.CodeRollbackNotApproved,
		},
		{
			name: "older than the last five", doc: rollbackDoc(release(1), 10, now, policyDigest),
			status: http.StatusConflict, code: chain.CodeRollbackNotApproved,
		},
		{
			name: "forward", edit: func(r *rollbackRig) {
				fake := approved()
				fake.Releases[5].Serving, fake.Releases[2].Serving = false, true
				r.options.Approved = fake
			}, doc: servingDoc(rollbackDoc(release(5), 10, now, policyDigest), release(3)), status: http.StatusConflict,
			code: chain.CodeRollbackNotApproved,
		},
		{
			name: "test key", edit: func(r *rollbackRig) {
				r.options.Signers = seams.FakePolicySigners(signedBy(seams.SignerTestKey), nil)
			}, doc: rollbackDoc(release(4), 10, now, policyDigest), status: http.StatusForbidden,
			code: chain.CodeRollbackNotPerson,
		},
		{
			name: "ci", edit: func(r *rollbackRig) {
				r.options.Signers = seams.FakePolicySigners(signedBy(seams.SignerCI), nil)
			}, doc: rollbackDoc(release(4), 10, now, policyDigest), status: http.StatusForbidden,
			code: chain.CodeRollbackNotPerson,
		},
		{
			name: "outside the policy", edit: func(r *rollbackRig) {
				r.options.Signers = seams.FakePolicySigners(seams.SignedBy{}, chain.Refuse(chain.CodeSignerNotTrusted))
			}, doc: rollbackDoc(release(4), 10, now, policyDigest), status: http.StatusForbidden,
			code: chain.CodeRollbackNotPerson,
		},
	}
}

func rollbackRefusalsLater() []rollbackRefusal {
	return []rollbackRefusal{
		{
			name: "equal sequence", doc: rollbackDoc(release(4), 5, now, policyDigest), status: http.StatusConflict,
			code: chain.CodeRollbackOldSequence,
		},
		{
			name: "stale", doc: rollbackDoc(release(4), 10, now.Add(-6*time.Minute), policyDigest),
			status: http.StatusConflict, code: chain.CodeRollbackExpired,
		},
		{
			name: "from the future", doc: rollbackDoc(release(4), 10, now.Add(6*time.Minute), policyDigest),
			status: http.StatusConflict, code: chain.CodeRollbackExpired,
		},
		{
			name: "policy changed", doc: rollbackDoc(release(4), 10, now, release(8)), status: http.StatusConflict,
			code: chain.CodeRollbackPolicyChanged,
		},
		{
			name: "not held", edit: func(r *rollbackRig) { r.rerun.missing = true },
			doc: rollbackDoc(release(4), 10, now, policyDigest), status: http.StatusConflict,
			code: chain.CodeRollbackNotApproved,
		},
		{
			name: "approved unreadable", edit: func(r *rollbackRig) { r.options.Approved = failingApproved{} },
			doc: rollbackDoc(release(4), 10, now, policyDigest), status: http.StatusInternalServerError,
			code: chain.CodeStateNotWritable,
		},
	}
}

// @obligation UE-16
// AC-21: a never-approved target, one outside the last five, one not older than the serving release, a test-key or
// CI signature, a replayed or equal sequence, an expired request and an old policy digest are refused
// with their named codes, and nothing runs.
func TestUE16ARollbackOutsideTheRulesIsRefused(t *testing.T) {
	cases := append(rollbackRefusals(), rollbackRefusalsLater()...)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rig := newRollbackRig(t)
			if _, err := rig.options.Sequences.Take(streamRollback, staging, 5); err != nil {
				t.Fatal(err)
			}
			if c.edit != nil {
				c.edit(rig)
			}
			rig.put(t, c.doc).is(t, c.status, c.code)
			if len(rig.rerun.ran) != 0 {
				t.Fatal("a refused rollback ran")
			}
		})
	}
}

// @obligation UE-16
// The body is read before the signature: the media type, the bundle, the payload type and the request's shape and
// environment; a rollback that fails when run answers 409 with its code; a replayed request is refused.
func TestUE16ABadRollbackBodyIsRefused(t *testing.T) {
	rig := newRollbackRig(t)
	h := NewRollbackHandler(rig.options)
	path := "/_baori/v1/environments/" + staging + "/rollback"
	good := bundleOf(envelope(t, dsse.PayloadTypeRollbackRequest, rollbackDoc(release(4), 10, now, policyDigest)))
	send(t, h, http.MethodPut, path, "application/json", good).is(t, http.StatusBadRequest, chain.CodeWrongMediaType)
	send(t, h, http.MethodPut, path, bundleType, []byte("{}")).is(t, http.StatusBadRequest, chain.CodeBadBundle)
	other := rollbackDoc(release(4), 10, now, policyDigest)
	other["environment"] = "qa"
	rig.put(t, other).is(t, http.StatusBadRequest, chain.CodeBadBundle)
	send(t, h, http.MethodPut, "/_baori/v1/environments/qa/rollback", bundleType, good).is(t, http.StatusConflict,
		chain.CodeRollbackNotApproved)
	rig.rerun.outcome = seams.Outcome{Stage: seams.StageFailed, Code: "engine-down"}
	send(t, h, http.MethodPut, path, bundleType, good).is(t, http.StatusConflict, "engine-down")
	send(t, h, http.MethodPut, path, bundleType, good).is(t, http.StatusConflict, chain.CodeRollbackOldSequence)
	rig.options.Sequences = &Sequences{Dir: unwritable}
	rig.put(t, rollbackDoc(release(4), 12, now, policyDigest)).is(t, http.StatusInternalServerError,
		chain.CodeStateNotWritable)
}

// @obligation UE-18
// FR-27: GET approved answers the last five releases approved for the environment, newest first, with their date and
// whether each is serving; an unknown, an empty and a malformed environment get the same empty answer.
func TestUE16TheApprovedReleasesAreListed(t *testing.T) {
	h := NewApprovedHandler(ApprovedOptions{
		Policies: policies{digest: policyDigest}, Approved: approved(), Now: clockNow, Limiter: roomy(),
	})
	got := send(t, h, http.MethodGet, "/_baori/v1/environments/"+staging+"/approved", "", nil)
	got.is(t, http.StatusOK, "")
	list, _ := got.body["releases"].([]any)
	first, _ := list[0].(map[string]any)
	if len(list) != 5 || first["release_digest"] != release(6) || first["serving"] != true ||
		first["approved_at"] != "2026-12-01T11:00:00Z" || got.header.Get(PolicyDigestHeader) != policyDigest {
		t.Fatalf("got %v, want five releases newest first", got.body)
	}
	for _, environment := range []string{"unknown", "Bad_Name"} {
		empty := send(t, h, http.MethodGet, "/_baori/v1/environments/"+environment+"/approved", "", nil)
		if list, _ := empty.body["releases"].([]any); empty.status != http.StatusOK || len(list) != 0 {
			t.Fatalf("%s: got %d %v, want the empty answer", environment, empty.status, empty.body)
		}
	}
	broken := NewApprovedHandler(ApprovedOptions{Approved: failingApproved{}, Now: clockNow})
	send(t, broken, http.MethodGet, "/_baori/v1/environments/"+staging+"/approved", "", nil).is(t,
		http.StatusInternalServerError, chain.CodeStateNotWritable)
}
