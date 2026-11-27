package gate

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// @obligation UE-27
// TestUE27AdmittedSinceStartsAtTheLastPersonSignedRelease proves the ledger lists an environment's last person-signed
// release and every release after it, oldest first, keeps other environments out, and lists all releases when no
// person signed one.
func TestUE27AdmittedSinceStartsAtTheLastPersonSignedRelease(t *testing.T) {
	ledger, err := OpenLedger(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rec := ledger.load()
	for _, one := range []Admitted{
		{Digest: "r1", Environment: staging, Signer: seams.SignerPerson},
		{Digest: "r2", Environment: staging, Signer: seams.SignerTestKey},
		{Digest: "r3", Environment: staging, Signer: seams.SignerPerson},
		{Digest: "p1", Environment: Production, Signer: seams.SignerTestKey},
		{Digest: "r4", Environment: staging, Signer: seams.SignerTestKey},
		{Digest: "r5", Environment: staging, Signer: seams.SignerCI},
	} {
		rec = rec.with(one)
	}
	if err := ledger.commit(rec); err != nil {
		t.Fatal(err)
	}
	for environment, want := range map[string]string{staging: "r3 r4 r5", Production: "p1", "qa": ""} {
		since, err := ledger.AdmittedSince(environment)
		if got := digestsOfAdmitted(since); err != nil || got != want {
			t.Fatalf("%s: got %q, %v, want %q", environment, got, err, want)
		}
	}
}

func digestsOfAdmitted(list []Admitted) string {
	out := make([]string, 0, len(list))
	for _, one := range list {
		out = append(out, one.Digest)
	}
	return strings.Join(out, " ")
}

// @obligation UE-27
// TestUE27TheSignerKindOfAReleaseIsReadFromItsSigners proves the gate reads a person for a presence key, the test key
// for the silent key and none for a bundle that does not verify.
func TestUE27TheSignerKindOfAReleaseIsReadFromItsSigners(t *testing.T) {
	w := newWorld(t, staging, nil)
	payload := w.release(rel{})
	for name, c := range map[string]struct {
		signer testKey
		want   seams.SignerKind
	}{
		"a presence key": {w.ring.a, seams.SignerPerson}, "the test key": {w.ring.test, seams.SignerTestKey},
	} {
		bundle := bundleOf(t, "application/vnd.baori.release.v1+json", payload, c.signer)
		rel, err := readRelease(desiredOf(staging, payload, bundle, imageA), bundle)
		if err != nil {
			t.Fatal(err)
		}
		pols, err := w.gate.policiesOf(rel.doc)
		if err != nil {
			t.Fatal(err)
		}
		if got := w.gate.signerKind(rel, pols); got != c.want {
			t.Fatalf("%s: got %q, want %q", name, got, c.want)
		}
		rel.bundle = []byte("not a bundle")
		if got := w.gate.signerKind(rel, pols); got != "" {
			t.Fatalf("%s: got %q for a broken bundle, want none", name, got)
		}
	}
}
