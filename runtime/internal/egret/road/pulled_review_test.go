package road

import (
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// @obligation AC-25 AC-21 EF-14
// TestAC25EF14ADesiredStateNamingAPulledReleaseIsRefusedAcrossARestart proves a pulled release never serves again
// through the desired route: a desired state naming it is refused with desired-release-pulled before its sequence is
// taken or the runner sees it, also with a new pulled store on the same folder, and an unreadable store refuses
// state-not-writable.
func TestAC25EF14ADesiredStateNamingAPulledReleaseIsRefusedAcrossARestart(t *testing.T) {
	rig := newDesiredRig(t)
	dir := t.TempDir()
	pulled := &Pulled{Dir: dir}
	mark := PulledMark{PulledAt: now, RequestDigest: release(7)}
	if _, fresh, err := pulled.Mark(staging, releaseDigest, mark); err != nil || !fresh {
		t.Fatalf("got %v %v, want the release pulled", fresh, err)
	}
	rig.options.Pulled = pulled
	got := rig.put(t, staging, desiredUpload(t, desiredDoc(staging, 5)))
	got.is(t, http.StatusConflict, chain.CodeDesiredReleasePulled)
	if got.body["sentence"] != chain.Sentence(chain.CodeDesiredReleasePulled) {
		t.Fatalf("got %v, want the pulled sentence", got.body)
	}
	rig.options.Pulled = &Pulled{Dir: dir}
	rig.put(t, staging, desiredUpload(t, desiredDoc(staging, 6))).is(t, http.StatusConflict,
		chain.CodeDesiredReleasePulled)
	if len(rig.runner.Runs()) != 0 {
		t.Fatal("a pulled release reached the runner")
	}
	rig.options.Pulled = &Pulled{}
	rig.put(t, staging, desiredUpload(t, desiredDoc(staging, 5))).is(t, http.StatusCreated, "")
	rig.options.Pulled = &Pulled{Dir: unwritable}
	rig.put(t, staging, desiredUpload(t, desiredDoc(staging, 7))).is(t, http.StatusInternalServerError,
		chain.CodeStateNotWritable)
}

// @obligation AC-22 EF-14
// TestAC22EF14APullSignedWhileAnotherReleaseServedIsRefused proves the signed serving_release_digest binds: a pull
// signed while release 5 served, sent while release 6 serves, is refused with pull-not-serving and nothing is pulled.
func TestAC22EF14APullSignedWhileAnotherReleaseServedIsRefused(t *testing.T) {
	rig := newPullRig(t)
	doc := pullDoc(release(4), now)
	doc[fieldServing] = release(5)
	got := rig.put(t, release(4), doc)
	got.is(t, http.StatusConflict, chain.CodePullNotServing)
	if got.body["sentence"] != chain.Sentence(chain.CodePullNotServing) || rig.log.Len() != 0 {
		t.Fatalf("got %v, want the sentence and no audit record", got.body)
	}
	if _, pulled, err := (&Pulled{Dir: rig.options.Pulled.Dir}).Of(staging, release(4)); err != nil || pulled {
		t.Fatalf("got %v %v, want release 4 not pulled", pulled, err)
	}
	rig.put(t, release(4), pullDoc(release(4), now)).is(t, http.StatusCreated, "")
}
