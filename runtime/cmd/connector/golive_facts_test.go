package main

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/golive"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// @obligation AC-13 EF-09 EF-21
// TestEF21TheGoLivePageFactsNameSignersByLabelAndTheReach proves the Go live facts the connector binds name each
// signer of a waiting release and its approval by the label the policy in force gives the key, never a key id, with
// the role and the time, and the reach of the environment; a release not waiting shows no fact.
func TestEF21TheGoLivePageFactsNameSignersByLabelAndTheReach(t *testing.T) {
	one, two := newSigningKey(t), newSigningKey(t)
	_, parts := installed(t, one, two)
	created := testNow().Add(-time.Hour).Format(time.RFC3339)
	issued := testNow().Add(-time.Minute).Format(time.RFC3339)
	release, _ := json.Marshal(map[string]any{docCreated: created})
	approval, _ := json.Marshal(map[string]any{docIssued: issued})
	waiting := &waitingUploads{held: map[string]seams.DesiredUpload{}}
	waiting.hold(seams.DesiredUpload{
		Environment: stagingEnv, Desired: egret.DesiredState{ReleaseDigest: releaseOne},
		ReleaseBundle:  bundleOf(dsse.PayloadTypeRelease, release, one),
		ApprovalBundle: bundleOf(dsse.PayloadTypeApprovalStatement, approval, one, two),
	})
	facts := (&goLiveRunner{waiting: waiting}).facts(parts)
	got, err := facts(t.Context(), releaseOne)
	if err != nil {
		t.Fatal(err)
	}
	want := []golive.Signer{
		{Name: keyLabel, Role: roleReleased, At: at(t, created)},
		{Name: keyLabel, Role: roleApproved, At: at(t, issued)},
		{Name: keyLabel, Role: roleApproved, At: at(t, issued)},
	}
	if !reflect.DeepEqual(got, golive.Facts{Signers: want, Services: []string{"example.test"}}) {
		t.Fatalf("got facts %+v", got)
	}
	if none, err := facts(t.Context(), releaseA); err != nil || len(none.Signers) != 0 || none.Services != nil {
		t.Fatalf("a release not waiting gave %+v %v", none, err)
	}
	waiting.hold(seams.DesiredUpload{
		Environment: stagingEnv, Desired: egret.DesiredState{ReleaseDigest: releaseB},
		ReleaseBundle: bundleOf(dsse.PayloadTypeRelease, release, newSigningKey(t)),
	})
	if _, err := facts(t.Context(), releaseB); err == nil {
		t.Fatal("a release signed outside the policy showed its facts")
	}
}

// @obligation AC-13 EF-21
// TestEF21AReleaseWithNoApprovalYetShowsItsReleaseSignerAlone proves a waiting release with no approval statement yet
// shows the person who signed the release, by label and time, and no approver.
func TestEF21AReleaseWithNoApprovalYetShowsItsReleaseSignerAlone(t *testing.T) {
	one, two := newSigningKey(t), newSigningKey(t)
	_, parts := installed(t, one, two)
	created := testNow().Add(-time.Hour).Format(time.RFC3339)
	release, _ := json.Marshal(map[string]any{docCreated: created})
	waiting := &waitingUploads{held: map[string]seams.DesiredUpload{}}
	waiting.hold(seams.DesiredUpload{
		Environment: stagingEnv, Desired: egret.DesiredState{ReleaseDigest: releaseA},
		ReleaseBundle: bundleOf(dsse.PayloadTypeRelease, release, one),
	})
	got, err := (&goLiveRunner{waiting: waiting}).facts(parts)(t.Context(), releaseA)
	want := []golive.Signer{{Name: keyLabel, Role: roleReleased, At: at(t, created)}}
	if err != nil || !reflect.DeepEqual(got.Signers, want) {
		t.Fatalf("a release with no approval yet gave %+v %v, want its release signer alone", got, err)
	}
}

// @obligation AC-13 EF-21
// TestEF21TheGoLivePageNeverShowsAKeyIdAndReadsNoTimeItCannotTrust proves the reach of an environment lists each
// system host, then each domain, once and never empty; an environment the policy does not name reaches nothing; a key
// with no label shows as a person in the trust policy, never by its id; and a bundle or statement whose time does not
// read shows no time.
func TestEF21TheGoLivePageNeverShowsAKeyIdAndReadsNoTimeItCannotTrust(t *testing.T) {
	const crmHost = "crm.test"
	trust := contract.TrustPolicy{
		Keys: []contract.TrustPolicyKeysItem{{KeyID: "sha256:unlabelled"}, {KeyID: "sha256:labelled", Label: "Ana"}},
		Environments: map[string]contract.TrustPolicyEnvironmentsValue{stagingEnv: {
			Reach: contract.TrustPolicyEnvironmentsValueReach{
				Systems: []contract.TrustPolicyEnvironmentsValueReachSystemsItem{{Host: crmHost}, {Host: ""}},
				Domains: []string{crmHost, "shop.test"},
			},
		}},
	}
	if got := servicesOf(trust, stagingEnv); !reflect.DeepEqual(got, []string{crmHost, "shop.test"}) {
		t.Errorf("the reach was %v, want each host and domain once", got)
	}
	if got := servicesOf(trust, "nowhere"); got != nil {
		t.Errorf("an environment the policy does not name reached %v", got)
	}
	if nameOf(trust, "sha256:unlabelled") != unnamedSigner || nameOf(trust, "sha256:other") != unnamedSigner ||
		nameOf(trust, "sha256:labelled") != "Ana" {
		t.Error("a key with no label was not shown as a person in the trust policy")
	}
	key := newSigningKey(t)
	notBase64 := []byte(`{"mediaType":"` + dsse.BundleMediaType + `","dsseEnvelope":{"payloadType":"x","payload":"*"}}`)
	for name, bundle := range map[string][]byte{
		"not a bundle":  []byte("not json"),
		"not base64":    notBase64,
		"not json":      bundleOf(dsse.PayloadTypeRelease, []byte("not json"), key),
		"no time":       bundleOf(dsse.PayloadTypeRelease, []byte(`{"created_at":"yesterday"}`), key),
		"time not text": bundleOf(dsse.PayloadTypeRelease, []byte(`{"issued_at":5}`), key),
	} {
		if got := signedAt(bundle); !got.IsZero() {
			t.Errorf("%s gave the time %v", name, got)
		}
	}
}

// docCreated is where a release says when it was made.
const docCreated = "created_at"

// at is a time the test wrote in RFC 3339.
func at(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
