package main

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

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
	release, _ := json.Marshal(map[string]any{"created_at": created})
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

// at is a time the test wrote in RFC 3339.
func at(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
