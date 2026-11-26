package road

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/seams/seamstest"
)

func peopleDoc(environment, projectID string) map[string]any {
	return map[string]any{
		"project": projectID, keyEnvironment: environment, "people": []string{"qa@example.test"},
		fieldIssued: "2026-12-01T11:59:00Z", fieldContract: "1",
	}
}

// peopleBundle is a Sigstore bundle of a people document, and the digest of its payload.
func peopleBundle(t *testing.T, doc map[string]any) ([]byte, string) {
	t.Helper()
	env := envelope(t, dsse.PayloadTypePeopleDocument, doc)
	bundle := bundleOf(env)
	payload, ok := signedPayload(bundle, dsse.PayloadTypePeopleDocument)
	if !ok {
		t.Fatal("the test bundle does not read")
	}
	return bundle, chain.DigestOf(payload)
}

func putPeople(t *testing.T, h http.Handler, digest string, bundle []byte) sent {
	t.Helper()
	return send(t, h, http.MethodPut, "/_baori/v1/people/"+digest, bundleType, bundle)
}

// @obligation UE-15
// The connector's people store passes the shared PeopleStore contract: write-once by digest.
func TestUE15PeopleFilesAreWriteOnceByDigest(t *testing.T) {
	dir := t.TempDir()
	seamstest.PeopleStore(t, PeopleFiles{Dir: dir})
	info, err := os.Stat(filepath.Join(dir, peopleFolder,
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.json"))
	if err == nil && info.Mode().Perm() != 0o600 {
		t.Fatalf("got mode %v, want 0600", info.Mode().Perm())
	}
	if _, err := (PeopleFiles{Dir: dir}).Get(context.Background(), "../x"); !errors.Is(err, seams.ErrNotFound) {
		t.Fatalf("got %v for a path digest, want not found", err)
	}
	bad := filepath.Join(dir, peopleFolder, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb.json")
	_ = os.WriteFile(bad, []byte("x"), 0o600)
	if _, err := (PeopleFiles{Dir: dir}).Get(context.Background(), "sha256:"+filepath.Base(bad)[:64]); err == nil {
		t.Fatal("a broken file read")
	}
}

// @obligation UE-15
// AC-20: a people document signed by a policy key is stored once by its digest, the digest people_document names; the
// same bundle again is 200, another bundle of the same digest is refused, and the stored document reads back.
func TestUE15APeopleDocumentIsStoredByDigest(t *testing.T) {
	store := PeopleFiles{Dir: t.TempDir()}
	signers := seams.FakePolicySigners(signedBy(seams.SignerPerson), nil)
	h := NewPeopleHandler(PeopleOptions{
		Policies: policies{digest: policyDigest}, Signers: signers, People: store, Now: clockNow,
	})
	bundle, digest := peopleBundle(t, peopleDoc(staging, project))
	got := putPeople(t, h, digest, bundle)
	got.is(t, http.StatusCreated, "")
	if got.header.Get(PolicyDigestHeader) != policyDigest {
		t.Fatal("the reply did not name the policy")
	}
	putPeople(t, h, digest, bundle).is(t, http.StatusOK, "")
	var other map[string]any
	_ = json.Unmarshal(bundle, &other)
	other["dsseEnvelope"].(map[string]any)["signatures"] = []map[string]string{{"keyid": "other", "sig": "c2ln"}}
	resigned, _ := json.Marshal(other)
	putPeople(t, h, digest, resigned).is(t, http.StatusBadRequest, chain.CodeDigestMismatch)
	doc, err := store.Get(context.Background(), digest)
	if err != nil || doc.Environment != staging || doc.Project != project || len(doc.People) != 1 {
		t.Fatalf("got %+v, %v, want the stored document", doc, err)
	}
}

// @obligation UE-15
// AC-4, AC-20: a document of another project or of an environment the policy does not hold is people-not-in-policy;
// a bundle whose payload is not the path digest, one not signed by a policy key, one that does not read and one that
// is not a people document are refused before anything is stored.
func TestUE15APeopleDocumentOutsideThePolicyIsRefused(t *testing.T) {
	store := PeopleFiles{Dir: t.TempDir()}
	options := PeopleOptions{
		Signers: seams.FakePolicySigners(signedBy(seams.SignerPerson), nil), People: store,
		Now: clockNow, Limiter: roomy(),
	}
	h := NewPeopleHandler(options)
	for _, doc := range []map[string]any{peopleDoc("qa", project), peopleDoc(staging, "P-01M89HTRXP29V1Q0SWGP814FR6")} {
		bundle, digest := peopleBundle(t, doc)
		putPeople(t, h, digest, bundle).is(t, http.StatusConflict, chain.CodePeopleNotInPolicy)
	}
	bundle, digest := peopleBundle(t, peopleDoc(staging, project))
	_, otherDigest := peopleBundle(t, peopleDoc("qa", project))
	putPeople(t, h, otherDigest, bundle).is(t, http.StatusBadRequest, chain.CodeDigestMismatch)
	putPeople(t, h, "sha256:0", bundle).is(t, http.StatusBadRequest, chain.CodeDigestMismatch)
	send(t, h, http.MethodPut, "/_baori/v1/people/"+digest, "application/json", bundle).is(t,
		http.StatusBadRequest, chain.CodeWrongMediaType)
	putPeople(t, h, digest, []byte("{}")).is(t, http.StatusBadRequest, chain.CodeBadBundle)
	bad := peopleDoc(staging, project)
	bad["people"] = "everyone"
	badBundle, badDigest := peopleBundle(t, bad)
	putPeople(t, h, badDigest, badBundle).is(t, http.StatusBadRequest, chain.CodeBadBundle)
	options.Signers = seams.FakePolicySigners(seams.SignedBy{}, chain.Refuse(chain.CodeSignerNotTrusted))
	putPeople(t, NewPeopleHandler(options), digest, bundle).is(t, http.StatusForbidden, chain.CodeSignerNotTrusted)
	options.Signers = seams.FakePolicySigners(signedBy(seams.SignerPerson), nil)
	options.People = PeopleFiles{Dir: unwritable}
	putPeople(t, NewPeopleHandler(options), digest, bundle).is(t, http.StatusInternalServerError,
		chain.CodeStateNotWritable)
}
