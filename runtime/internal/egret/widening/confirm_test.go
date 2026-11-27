package widening

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/passkey"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// @obligation UE-26
// TestUE26ConfirmingTakesTheWideningOnce proves a passkey confirmation bound to the digest applies the change once,
// and a second confirmation is widening-not-waiting.
func TestUE26ConfirmingTakesTheWideningOnce(t *testing.T) {
	r := newRig(t)
	path := "/_baori/v1/widening/" + r.waiting.Digest
	wantPage(t, r.post(path, r.answered(seams.PurposeWidening, r.waiting.Digest, r.waiting.Digest)), http.StatusOK,
		"Change confirmed")
	wantPage(t, r.post(path, r.answered(seams.PurposeWidening, r.waiting.Digest, r.waiting.Digest)),
		http.StatusConflict, `data-code="widening-not-waiting"`)
	if len(r.applied) != 1 || r.applied[0].Digest != r.waiting.Digest {
		t.Fatalf("got %d applied, want one", len(r.applied))
	}
}

// @obligation UE-26
// TestUE26ACrossSiteFormOrAWrongBindingChangesNothing proves AC-56 on the widening page: a form with no passkey, a
// passkey bound to another digest, a form whose digest differs and a path that is not a digest change nothing.
func TestUE26ACrossSiteFormOrAWrongBindingChangesNothing(t *testing.T) {
	r := newRig(t)
	path := "/_baori/v1/widening/" + r.waiting.Digest
	wantPage(t, r.post(path, url.Values{passkey.FieldDigest: {r.waiting.Digest}}), http.StatusBadRequest,
		`data-code="passkey-refused"`)
	wantPage(t, r.post(path, r.answered(seams.PurposeWidening, docOld, r.waiting.Digest)), http.StatusBadRequest,
		`data-code="passkey-refused"`)
	wantPage(t, r.post(path, r.answered(seams.PurposeWidening, r.waiting.Digest, docOld)), http.StatusBadRequest,
		`data-code="digest-mismatch"`)
	wantPage(t, r.get("/_baori/v1/widening/nope"), http.StatusBadRequest, `data-code="digest-mismatch"`)
	wantPage(t, r.get("/_baori/v1/widening/"+docOld), http.StatusConflict, `data-code="widening-not-waiting"`)
	if len(r.applied) != 0 {
		t.Fatal("got the change applied")
	}
}

// TestFailuresAnswerTheirPages proves an apply the chain refuses, a policy in force that cannot be read, a store that
// cannot be read, a form that does not parse and one over the limit each answer a page.
func TestFailuresAnswerTheirPages(t *testing.T) {
	r := newRig(t)
	path := "/_baori/v1/widening/" + r.waiting.Digest
	r.policies.err = errors.New("disk")
	wantPage(t, r.post(path+"/show", r.answered(seams.PurposeShow, r.waiting.Digest, r.waiting.Digest)), 500)
	r.policies.err = nil
	r.policies.current.Payload = []byte("{")
	wantPage(t, r.post(path+"/show", r.answered(seams.PurposeShow, r.waiting.Digest, r.waiting.Digest)), 500)
	r.applyErr = chain.Refuse("policy-sequence-skipped")
	wantPage(t, r.post(path, r.answered(seams.PurposeWidening, r.waiting.Digest, r.waiting.Digest)),
		http.StatusConflict, `data-code="policy-sequence-skipped"`)
	bad := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, strings.NewReader("%zz"))
	bad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	answer := httptest.NewRecorder()
	r.h.ServeHTTP(answer, bad)
	wantPage(t, answer, http.StatusBadRequest, `data-code="passkey-refused"`)
	long := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path,
		strings.NewReader(strings.Repeat("a", int(chain.PageMaxBody)+1)))
	long.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	long.ContentLength = -1
	answer = httptest.NewRecorder()
	r.h.ServeHTTP(answer, long)
	wantPage(t, answer, http.StatusRequestEntityTooLarge)
}

// TestABrokenStoreRefuses proves a waiting file that cannot be read answers a 500 page and refuses a confirmation,
// and a store that cannot be made or written refuses.
func TestABrokenStoreRefuses(t *testing.T) {
	r := newRig(t)
	path := "/_baori/v1/widening/" + r.waiting.Digest
	_ = os.WriteFile(r.store.path, []byte("{"), 0o600)
	wantPage(t, r.get(path), 500)
	if _, err := r.store.Confirm(context.Background(), r.waiting.Digest, personA); err == nil {
		t.Fatal("got a broken store confirmed")
	}
	file := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(file, nil, 0o600)
	if _, err := Open(file); err == nil {
		t.Fatal("got a store under a file")
	}
	gone := &Store{path: filepath.Join(t.TempDir(), "missing", waitingFile)}
	if err := gone.Hold(context.Background(), r.waiting); err == nil {
		t.Fatal("got a hold into a folder that is gone")
	}
}

// TestDetailWithoutPeopleOrLimits proves the detail says a people list is not here yet with no people store or no
// document, and leaves out the limits when neither policy has any.
func TestDetailWithoutPeopleOrLimits(t *testing.T) {
	h := handler{opts: Options{}}
	if got := h.added(context.Background(), "staging", docOld, docNew); !got.Missing {
		t.Fatal("got names with no people store")
	}
	h.opts.People = &seams.FakePeopleStore{}
	if got := h.added(context.Background(), "staging", docOld, docNew); !got.Missing {
		t.Fatal("got names with no document")
	}
	if lines := limitLines(nil, nil); lines != nil {
		t.Fatalf("got %v, want no limit lines", lines)
	}
	r := newRig(t)
	r.policies.current = chain.Signed{}
	wantPage(t, r.post("/_baori/v1/widening/"+r.waiting.Digest+"/show",
		r.answered(seams.PurposeShow, r.waiting.Digest, r.waiting.Digest)), 500)
}
