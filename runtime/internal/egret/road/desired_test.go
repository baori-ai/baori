package road

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

const releaseDigest = "sha256:3333333333333333333333333333333333333333333333333333333333333333"

// thisServer is the id of the server the road tests run on, as the connector prints its fingerprint.
const thisServer = "5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e"

type desiredRig struct {
	runner    *seams.FakeDesiredRunner
	progress  *Progress
	sequences *Sequences
	options   DesiredOptions
}

func newDesiredRig(t *testing.T) *desiredRig {
	t.Helper()
	rig := &desiredRig{
		runner:    &seams.FakeDesiredRunner{Outcome: seams.Outcome{Stage: seams.StageLive}},
		progress:  &Progress{},
		sequences: &Sequences{Dir: t.TempDir()},
	}
	rig.options = DesiredOptions{
		Policies: policies{digest: policyDigest}, Signers: seams.FakePolicySigners(signedBy(seams.SignerTestKey), nil),
		Runner: rig.runner, Sequences: rig.sequences, Progress: rig.progress, Environment: staging, Now: clockNow,
		Server: func() string { return thisServer },
	}
	return rig
}

// desiredDoc is a desired state of an environment at a sequence, as the laptop writes it.
func desiredDoc(environment string, sequence int64) map[string]any {
	fresh := egret.NewFreshness(now, 30*60e9, sequence)
	return map[string]any{
		keyEnvironment: environment, "server": thisServer, "release_digest": releaseDigest,
		"sigstore_bundle_ref": map[string]any{fieldDigest: releaseDigest, "media_type": dsse.BundleMediaType},
		"target_platform":     "linux/amd64",
		"trust_policy":        map[string]any{fieldDigest: policyDigest, fieldSequence: 3},
		"trusted_root_ref":    map[string]any{"serial": 1, "expires_at": "2027-11-25T00:00:00Z", fieldDigest: releaseDigest},
		"registry":            "source", "image_signature": "", "image_payload": "", "projection_hash": releaseDigest,
		"config_version": "r1", "policy_version": "3", "snapshot_version": "1",
		"actions": []string{"replace", "health", "report"}, fieldIssued: fresh.IssuedAt, "expires_at": fresh.ExpiresAt,
		"nonce": fresh.Nonce, fieldSequence: sequence, fieldContract: "1",
	}
}

func desiredUpload(t *testing.T, doc map[string]any) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"desired":         json.RawMessage(envelope(t, dsse.PayloadTypeC9DesiredState, doc)),
		"release_bundle":  base64.StdEncoding.EncodeToString([]byte("release bundle")),
		"approval_bundle": base64.StdEncoding.EncodeToString([]byte("approval bundle")),
	})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func (rig *desiredRig) put(t *testing.T, environment string, body []byte) sent {
	t.Helper()
	return send(t, NewDesiredHandler(rig.options), http.MethodPut, "/_baori/v1/environments/"+environment+"/desired",
		desiredType, body)
}

// @obligation UE-12
// AC-16: a laptop-signed desired state PUT to staging with no Egret is handed to the runner with its bundles and the
// signer, progress reads received then live, and the reply names the policy the server holds.
func TestUE12ADesiredStateOnTheRoadRunsOnStaging(t *testing.T) {
	rig := newDesiredRig(t)
	var seen []seams.Stage
	rig.runner = &seams.FakeDesiredRunner{Outcome: seams.Outcome{Stage: seams.StageLive}}
	rig.options.Runner = observing{next: rig.runner, progress: rig.progress, seen: &seen}
	got := rig.put(t, staging, desiredUpload(t, desiredDoc(staging, 5)))
	got.is(t, http.StatusCreated, "")
	if got.header.Get("baori-policy-digest") != policyDigest || got.body["stage"] != live {
		t.Fatalf("got %v %v, want live with the policy digest header", got.header, got.body)
	}
	handedOn(t, rig.runner.Runs())
	blocks := rig.progress.Blocks()
	if len(seen) != 1 || seen[0] != seams.StageReceived || len(blocks) != 1 || blocks[0].Stage != live ||
		blocks[0].ReleaseDigest != releaseDigest {
		t.Fatalf("got %v then %+v, want received then live", seen, blocks)
	}
}

// handedOn proves the one upload the runner got is the verified one, with its bundles and signer.
func handedOn(t *testing.T, runs []seams.DesiredUpload) {
	t.Helper()
	if len(runs) != 1 {
		t.Fatalf("got %d runs, want 1", len(runs))
	}
	up := runs[0]
	if up.Environment != staging || string(up.ReleaseBundle) != "release bundle" ||
		string(up.ApprovalBundle) != "approval bundle" || up.Desired.Sequence != 5 ||
		up.Signed.PolicyDigest != policyDigest || !up.ReceivedAt.Equal(now) {
		t.Fatalf("got %+v, want the verified upload handed on", up)
	}
}

// observing records the progress stage the runner is called at.
type observing struct {
	next     seams.DesiredRunner
	progress *Progress
	seen     *[]seams.Stage
}

func (o observing) Run(ctx context.Context, up seams.DesiredUpload) seams.Outcome {
	*o.seen = append(*o.seen, seams.Stage(o.progress.Blocks()[0].Stage))
	return o.next.Run(ctx, up)
}

type desiredRefusal struct {
	name   string
	edit   func(*desiredRig)
	path   string
	doc    map[string]any
	status int
	code   string
}

func desiredRefusals() []desiredRefusal {
	withCompany := desiredDoc(staging, 9)
	withCompany["company_state"] = "active"
	return []desiredRefusal{
		{name: "outside policy", edit: func(r *desiredRig) {
			r.options.Signers = seams.FakePolicySigners(seams.SignedBy{}, chain.Refuse(chain.CodeSignerNotTrusted))
		}, doc: desiredDoc(staging, 9), status: http.StatusForbidden, code: chain.CodeDesiredOutsidePolicy},
		{name: "no policy", edit: func(r *desiredRig) {
			r.options.Signers = seams.FakePolicySigners(seams.SignedBy{}, chain.Refuse(chain.CodePolicyUnknown))
		}, doc: desiredDoc(staging, 9), status: http.StatusForbidden, code: chain.CodeDesiredOutsidePolicy},
		{name: "policy unreadable", edit: func(r *desiredRig) {
			r.options.Signers = seams.FakePolicySigners(seams.SignedBy{}, errors.New("disk"))
		}, doc: desiredDoc(staging, 9), status: http.StatusInternalServerError, code: chain.CodeStateNotWritable},
		{
			name: "other environment in the document", doc: desiredDoc("qa", 9), status: http.StatusConflict,
			code: chain.CodeDesiredOtherEnvironment,
		},
		{
			name: "not this server", path: "qa", doc: desiredDoc("qa", 9), status: http.StatusConflict,
			code: chain.CodeDesiredOtherEnvironment,
		},
		{
			name: "equal sequence", doc: desiredDoc(staging, 7), status: http.StatusConflict,
			code: chain.CodeDesiredOldSequence,
		},
		{
			name: "older sequence", doc: desiredDoc(staging, 6), status: http.StatusConflict,
			code: chain.CodeDesiredOldSequence,
		},
		{name: "company state", doc: withCompany, status: http.StatusBadRequest, code: chain.CodeBadBundle},
	}
}

// @obligation UE-12
// AC-16: an outside-policy signer, another environment and an older or equal sequence are refused with their named
// codes before anything is stored or run, and a body carrying company_state fails the closed schema.
func TestUE12ADesiredStateIsRefusedBeforeItIsStored(t *testing.T) {
	cases := desiredRefusals()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rig := newDesiredRig(t)
			if _, err := rig.sequences.Take(streamDesired, staging, 7); err != nil {
				t.Fatal(err)
			}
			if c.edit != nil {
				c.edit(rig)
			}
			path := staging
			if c.path != "" {
				path = c.path
			}
			rig.put(t, path, desiredUpload(t, c.doc)).is(t, c.status, c.code)
			if len(rig.runner.Runs()) != 0 || len(rig.progress.Blocks()) != 0 {
				t.Fatal("a refused desired state reached the runner")
			}
		})
	}
}

// @obligation UE-12
// The body is checked before the signature: the media type, the upload shape, its base64 bundles and the envelope's
// payload type; a body over 1 MiB is body-too-large.
func TestUE12ABadDesiredBodyIsRefused(t *testing.T) {
	rig := newDesiredRig(t)
	good := desiredUpload(t, desiredDoc(staging, 9))
	h := NewDesiredHandler(rig.options)
	path := "/_baori/v1/environments/" + staging + "/desired"
	send(t, h, http.MethodPut, path, "application/json", good).is(t, http.StatusBadRequest, chain.CodeWrongMediaType)
	send(t, h, http.MethodPut, path, desiredType, []byte(`{"desired":{}}`)).is(t, http.StatusBadRequest,
		chain.CodeBadBundle)
	var body map[string]any
	_ = json.Unmarshal(good, &body)
	body["release_bundle"] = "===="
	bad, _ := json.Marshal(body)
	send(t, h, http.MethodPut, path, desiredType, bad).is(t, http.StatusBadRequest, chain.CodeBadBundle)
	other, _ := json.Marshal(map[string]any{
		"desired":        json.RawMessage(envelope(t, dsse.PayloadTypeRelease, desiredDoc(staging, 9))),
		"release_bundle": "cmVsZWFzZQ==",
	})
	send(t, h, http.MethodPut, path, desiredType, other).is(t, http.StatusBadRequest, chain.CodeBadBundle)
	huge := []byte(strings.Repeat("x", int(chain.DesiredMaxBody)+1))
	send(t, h, http.MethodPut, path, desiredType, huge).is(t, http.StatusRequestEntityTooLarge, chain.CodeBodyTooLarge)
	send(t, h, http.MethodPut, "/_baori/v1/environments/Bad_Name/desired", desiredType, good).is(t,
		http.StatusConflict, chain.CodeDesiredOtherEnvironment)
	rig.sequences.Dir = unwritable
	rig.sequences.held = nil
	send(t, NewDesiredHandler(rig.options), http.MethodPut, path, desiredType, good).is(t,
		http.StatusInternalServerError, chain.CodeStateNotWritable)
}

// @obligation UE-20
// FR-30: a desired state naming an environment beyond the plan limit is refused with plan-limit-environments, its
// sentence carrying the plan's own number.
func TestUE12ADesiredStateBeyondThePlanLimitIsRefused(t *testing.T) {
	rig := newDesiredRig(t)
	policy := trustPolicy()
	policy.Limits = &contract.TrustPolicyLimits{MaxEnvironments: 1}
	policy.Environments["qa"] = policy.Environments[staging]
	signed := signedBy(seams.SignerTestKey)
	signed.Policy = policy
	rig.options.Signers = seams.FakePolicySigners(signed, nil)
	got := rig.put(t, staging, desiredUpload(t, desiredDoc(staging, 9)))
	got.is(t, http.StatusConflict, chain.CodePlanLimitEnvironments)
	if sentence, _ := got.body["sentence"].(string); sentence != chain.PlanLimitSentence(1) {
		t.Fatalf("got %q, want the plan sentence with 1", sentence)
	}
}

// @obligation UE-12
// A production release waiting for its Go live confirmation answers 202 pending at received; a refused run answers
// 409 with the runner's code and progress failed.
func TestUE12TheRunnerOutcomeIsAnswered(t *testing.T) {
	rig := newDesiredRig(t)
	rig.runner.Outcome = seams.Outcome{Stage: seams.StageReceived, Code: chain.CodeGoLiveNoPasskey, Pending: true}
	got := rig.put(t, staging, desiredUpload(t, desiredDoc(staging, 9)))
	got.is(t, http.StatusAccepted, chain.CodeGoLiveNoPasskey)
	if got.body["pending"] != true {
		t.Fatalf("got %v, want pending", got.body)
	}
	rig.runner.Outcome = seams.Outcome{Stage: seams.StageFailed, Code: "release-outside-policy"}
	rig.put(t, staging, desiredUpload(t, desiredDoc(staging, 10))).is(t, http.StatusConflict, "release-outside-policy")
	if blocks := rig.progress.Blocks(); blocks[0].Stage != "failed" {
		t.Fatalf("got %+v, want failed", blocks)
	}
	rig.options.Policies = policies{err: errors.New("disk")}
	if got := rig.put(t, staging, desiredUpload(t, desiredDoc(staging, 11))); got.header.Get(PolicyDigestHeader) != "" {
		t.Fatal("a policy that does not read was named")
	}
}

// @obligation UE-12
// TestUE12ADesiredStateForAnotherServerIsRefusedBeforeItsSequenceIsTaken proves FR-24's "names this server": a desired
// state signed for another server, or for none, is refused with desired-other-server, nothing runs and its sequence
// is not spent, so the same sequence still runs here when it names this server.
func TestUE12ADesiredStateForAnotherServerIsRefusedBeforeItsSequenceIsTaken(t *testing.T) {
	rig := newDesiredRig(t)
	for _, server := range []string{"6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f6f", ""} {
		doc := desiredDoc(staging, 7)
		doc["server"] = server
		rig.put(t, staging, desiredUpload(t, doc)).is(t, http.StatusConflict, chain.CodeDesiredOtherServer)
	}
	if len(rig.runner.Runs()) != 0 {
		t.Fatalf("a desired state for another server ran: %d", len(rig.runner.Runs()))
	}
	rig.put(t, staging, desiredUpload(t, desiredDoc(staging, 7))).is(t, http.StatusCreated, "")
}

// @obligation UE-12
// TestUE12AServerThatDoesNotKnowItsOwnIDRefusesEveryDesiredState proves the check fails closed: a road with no server
// id, or an empty one, takes no desired state.
func TestUE12AServerThatDoesNotKnowItsOwnIDRefusesEveryDesiredState(t *testing.T) {
	for _, server := range []func() string{nil, func() string { return "" }} {
		rig := newDesiredRig(t)
		rig.options.Server = server
		rig.put(t, staging, desiredUpload(t, desiredDoc(staging, 7))).is(t, http.StatusConflict,
			chain.CodeDesiredOtherServer)
	}
}

// A plain server refuses a desired state signed for a location gate before its sequence is taken, so the same sequence
// still works for one that names no location.
//
// @obligation AC-73
func TestAC73APlainServerRefusesADesiredStateThatNamesALocation(t *testing.T) {
	rig := newDesiredRig(t)
	doc := desiredDoc(staging, 5)
	doc["location"] = "amsterdam"
	rig.put(t, staging, desiredUpload(t, doc)).is(t, http.StatusConflict, chain.CodeDesiredOtherLocation)
	if runs := rig.runner.Runs(); len(runs) != 0 {
		t.Fatalf("AC-73 the runner got %d uploads, want none", len(runs))
	}
	rig.put(t, staging, desiredUpload(t, desiredDoc(staging, 5))).is(t, http.StatusCreated, "")
}
