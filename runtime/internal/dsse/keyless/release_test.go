package keyless_test

import (
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
)

// The release bundle was recorded from the fake Fulcio and Rekor of packages/baori/test/release-keyless.test.ts: a
// leaf with an SCT, a tlog entry with a SET, an inclusion proof and a signed checkpoint, over a release.json payload.
const (
	releaseBundle = "release.sigstore.json"
	releaseRoot   = "fake-root.json"
	releaseURI    = "https://github.com/acme/refund-helper/.github/workflows/release.yml@refs/heads/main"
)

func releasePin() keyless.Identity {
	return keyless.Identity{
		Issuer:     "https://token.actions.githubusercontent.com",
		SubjectURI: releaseURI,
		Claims: map[string]string{
			keyless.SourceRepositoryIdentifier:      "495574555",
			keyless.SourceRepositoryOwnerIdentifier: "71096353",
		},
	}
}

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return data
}

// verifyRelease verifies a bundle as a release against the recorded fake root, at a time the root is in force.
func verifyRelease(t *testing.T, id keyless.Identity, bundle []byte, want dsse.PayloadType) ([]byte, string) {
	t.Helper()
	root, err := keyless.LoadTrustedRoot(readTestdata(t, releaseRoot))
	if err != nil {
		t.Fatalf("loading the recorded root: %v", err)
	}
	now := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	payload, err := keyless.NewVerifier(root, id, func() time.Time { return now }).Verify(bundle, want)
	code := codeOf(t, err)
	if code != "" && payload != nil {
		t.Errorf("a refusal returned payload bytes")
	}
	return payload, code
}

// changed gives the recorded release bundle with one change made to its JSON.
func changed(t *testing.T, change func(b map[string]any)) []byte {
	t.Helper()
	var b map[string]any
	if err := json.Unmarshal(readTestdata(t, releaseBundle), &b); err != nil {
		t.Fatalf("reading the recorded bundle: %v", err)
	}
	change(b)
	out, err := json.Marshal(b)
	if err != nil {
		t.Fatalf("writing the changed bundle: %v", err)
	}
	return out
}

func tlogEntry(b map[string]any) map[string]any {
	material, _ := b["verificationMaterial"].(map[string]any)
	entries, _ := material["tlogEntries"].([]any)
	entry, _ := entries[0].(map[string]any)
	return entry
}

// @obligation AC-30
func TestEF19AC30ReleasePayloadTypeVerifiesKeyless(t *testing.T) {
	raw := readTestdata(t, releaseBundle)
	payload, code := verifyRelease(t, releasePin(), raw, dsse.PayloadTypeRelease)
	if code != "" {
		t.Fatalf("EF-19 AC-30: got %q, want the recorded release bundle accepted", code)
	}
	var b struct {
		DSSE struct {
			Payload string `json:"payload"`
		} `json:"dsseEnvelope"`
	}
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatalf("reading the recorded bundle: %v", err)
	}
	if want, _ := base64.StdEncoding.DecodeString(b.DSSE.Payload); string(payload) != string(want) {
		t.Errorf("EF-19 AC-30: the payload returned is not the envelope's exact bytes")
	}
	if _, code := verifyRelease(t, releasePin(), raw, inToto); code != string(dsse.CodeWrongPayloadType) {
		t.Errorf("EF-19 AC-30: a release asked for as in-toto gave %q, want wrong-payload-type", code)
	}
}

// @obligation AC-30
func TestEF19AC30ReleaseKeylessRefusesWhatSigstoreRefuses(t *testing.T) {
	tampered := changed(t, func(b map[string]any) {
		env, _ := b["dsseEnvelope"].(map[string]any)
		env["payload"] = base64.StdEncoding.EncodeToString([]byte(`{"release":"other"}`))
	})
	noProof := changed(t, func(b map[string]any) { delete(tlogEntry(b), "inclusionProof") })
	noSET := changed(t, func(b map[string]any) { delete(tlogEntry(b), "inclusionPromise") })
	otherCheckpoint := changed(t, func(b map[string]any) {
		proof, _ := tlogEntry(b)["inclusionProof"].(map[string]any)
		checkpoint, _ := proof["checkpoint"].(map[string]any)
		envelope, _ := checkpoint["envelope"].(string)
		checkpoint["envelope"] = "rekor.fake.test - 1\n" + envelope[len("rekor.fake.test - "):]
	})
	otherTime := changed(t, func(b map[string]any) { tlogEntry(b)["integratedTime"] = "1700000000" })
	cases := map[string][]byte{
		"tampered payload":   tampered,
		"no inclusion proof": noProof,
		"no SET":             noSET,
		"other checkpoint":   otherCheckpoint,
		"other log time":     otherTime,
	}
	// A v0.3 bundle without an inclusion proof is not a bundle sigstore-go reads at all.
	want := map[string]dsse.Code{
		"tampered payload": dsse.CodeChangedBytes, "no inclusion proof": dsse.CodeMalformedEnvelope,
	}
	for name, raw := range cases {
		code := want[name]
		if code == "" {
			code = dsse.CodeWrongKey
		}
		if _, got := verifyRelease(t, releasePin(), raw, dsse.PayloadTypeRelease); got != string(code) {
			t.Errorf("EF-19 AC-30 %s: got %q, want %q", name, got, code)
		}
	}
}

// @obligation AC-30
func TestEF19AC30ReleaseKeylessIdentityIsExact(t *testing.T) {
	repo, owner := keyless.SourceRepositoryIdentifier, keyless.SourceRepositoryOwnerIdentifier
	nameOnly, mismatch := dsse.CodeIdentityNameOnly, dsse.CodeIdentityMismatch
	cases := map[string]struct {
		change func(*keyless.Identity)
		want   dsse.Code
	}{
		"other issuer":    {func(id *keyless.Identity) { id.Issuer = "https://gitlab.com" }, mismatch},
		"other subject":   {func(id *keyless.Identity) { id.SubjectURI += "x" }, mismatch},
		"repo id differs": {func(id *keyless.Identity) { id.Claims[repo] = "1" }, nameOnly},
		"owner differs":   {func(id *keyless.Identity) { id.Claims[owner] = "1" }, nameOnly},
		"pin omits 1.15":  {func(id *keyless.Identity) { delete(id.Claims, repo) }, nameOnly},
	}
	raw := readTestdata(t, releaseBundle)
	for name, c := range cases {
		id := releasePin()
		id.Claims = maps.Clone(id.Claims)
		c.change(&id)
		if _, code := verifyRelease(t, id, raw, dsse.PayloadTypeRelease); code != string(c.want) {
			t.Errorf("EF-19 AC-30 %s: got %q, want %q", name, code, c.want)
		}
	}
}

// @obligation AC-30
func TestEF19AC30InTotoStillVerifiesKeyless(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	bundle := readKitFile(t, provenance)
	if payload, code := verifyAt(t, loadRoot(t, "roots/current.json"), pinned(), now, bundle); code != "" ||
		len(payload) == 0 {
		t.Fatalf("EF-19 AC-30: the in-toto provenance bundle gave %q, want it accepted", code)
	}
	v := keyless.NewVerifier(loadRoot(t, "roots/current.json"), pinned(), func() time.Time { return now })
	if _, err := v.Verify(bundle, dsse.PayloadTypeRelease); codeOf(t, err) != string(dsse.CodeWrongPayloadType) {
		t.Errorf("EF-19 AC-30: an in-toto bundle asked for as a release gave %v, want wrong-payload-type", err)
	}
}
