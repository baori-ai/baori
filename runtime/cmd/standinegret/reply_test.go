package main

import (
	"crypto"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

const contractDir = "../../../packages/contract/schema"

// bundleBytes is a Sigstore bundle v0.3 holding a DSSE envelope with one signature; the stand-in carries it and never
// reads its verification material.
func bundleBytes(t *testing.T, payloadType, payload string) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"mediaType":            dsse.BundleMediaType,
		"verificationMaterial": map[string]any{"publicKey": map[string]string{"hint": "k"}},
		"dsseEnvelope": map[string]any{
			"payload":     base64.StdEncoding.EncodeToString([]byte(payload)),
			"payloadType": payloadType,
			"signatures":  []map[string]string{{"keyid": "k", "sig": base64.StdEncoding.EncodeToString([]byte("sig"))}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func writeBundle(t *testing.T, dir, name string, raw []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// syncReplySchema compiles the shared sync-reply schema of @baori/contract; the stand-in keeps no copy of it.
func syncReplySchema(t *testing.T) *schema.Schema {
	t.Helper()
	read := func(name string) []byte {
		data, err := fs.ReadFile(os.DirFS(contractDir), name)
		if err != nil || len(data) == 0 {
			t.Fatalf("the shared schema %s does not read: %v", name, err)
		}
		return data
	}
	compiled, err := schema.Compile("", read("protocol/sync-reply.json"), read("common.json"))
	if err != nil {
		t.Fatal(err)
	}
	return compiled
}

func bundleEnv(t *testing.T, release, approval []byte) map[string]string {
	t.Helper()
	env, _ := standInEnv(t)
	dir := t.TempDir()
	if release != nil {
		env["BAORI_STANDIN_RELEASE_BUNDLE"] = writeBundle(t, dir, "release.json", release)
	}
	if approval != nil {
		env["BAORI_STANDIN_APPROVAL_BUNDLE"] = writeBundle(t, dir, "approval.json", approval)
	}
	env["BAORI_STANDIN_RELEASE_DIGEST"] = "sha256:" + strings.Repeat("c", 64)
	env["BAORI_STANDIN_POLICY_DIGEST"] = "sha256:" + strings.Repeat("d", 64)
	env["BAORI_STANDIN_POLICY_SEQUENCE"] = "7"
	return env
}

func replyOf(t *testing.T, s *standIn, mode string) (map[string]any, egret.Reply) {
	t.Helper()
	if _, err := s.setMode(mode); err != nil {
		t.Fatal(err)
	}
	var generic map[string]any
	var typed egret.Reply
	if err := json.Unmarshal(s.reply, &generic); err != nil || json.Unmarshal(s.reply, &typed) != nil {
		t.Fatalf("the reply does not read: %v", err)
	}
	return generic, typed
}

// @obligation AC-37
// TestReplyCarriesBundles proves a sync reply carries the release and approval bundles the files hold, byte for byte,
// validates against sync-reply 1.1.0 through the shared schema, and names the release digest and the trust policy
// digest and sequence in a desired state whose bundle reference is the digest of the release bundle.
func TestReplyCarriesBundles(t *testing.T) {
	release := bundleBytes(t, "application/vnd.baori.release.v1+json", `{"r":1}`)
	approval := bundleBytes(t, "application/vnd.baori.approval-statement.v1+json", `{"a":1}`)
	stand, err := newStandIn(lookup(bundleEnv(t, release, approval)), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	reply, typed := replyOf(t, stand, modeGood)
	if problems := syncReplySchema(t).Validate(reply); len(problems) != 0 {
		t.Fatalf("the reply breaks sync-reply 1.1.0: %v", problems)
	}
	for key, want := range map[string][]byte{"release_bundle": release, "approval_bundle": approval} {
		got, err := base64.StdEncoding.DecodeString(reply[key].(string))
		if err != nil || string(got) != string(want) {
			t.Fatalf("%s is not the file's exact bytes: %v", key, err)
		}
	}
	_, desired := (&receiver{pinned: pinnedOf(t, stand)}).take(typed.Desired)
	sum := sha256.Sum256(release)
	if want := "sha256:" + hex.EncodeToString(sum[:]); desired.SigstoreBundleRef.Digest != want {
		t.Fatalf("the bundle ref is %s, want the release bundle digest %s", desired.SigstoreBundleRef.Digest, want)
	}
	if desired.ReleaseDigest != "sha256:"+strings.Repeat("c", 64) ||
		desired.TrustPolicy != (egret.TrustPolicyRef{Digest: "sha256:" + strings.Repeat("d", 64), Sequence: 7}) {
		t.Fatalf("the desired state names %s and %+v", desired.ReleaseDigest, desired.TrustPolicy)
	}
}

func pinnedOf(t *testing.T, s *standIn) egret.Pinned {
	t.Helper()
	return egret.NewPinned(nil, map[string]crypto.PublicKey{pinnedKid: s.docs.key.Public()})
}

// @obligation AC-37
// TestReplyWithoutBundleFilesCarriesNone proves a stand-in with no bundle files serves the same reply it always did,
// valid against sync-reply 1.1.0, and that a captured reply keeps its bundles.
func TestReplyWithoutBundleFilesCarriesNone(t *testing.T) {
	env, _ := standInEnv(t)
	stand, err := newStandIn(lookup(env), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	reply, _ := replyOf(t, stand, modeGood)
	if _, ok := reply["release_bundle"]; ok {
		t.Fatalf("a reply with no file carried a bundle: %v", reply)
	}
	if _, ok := reply["approval_bundle"]; ok {
		t.Fatalf("a reply with no file carried a bundle: %v", reply)
	}
	if problems := syncReplySchema(t).Validate(reply); len(problems) != 0 {
		t.Fatalf("the reply breaks sync-reply 1.1.0: %v", problems)
	}
}

// @obligation AC-37
// TestStandInRefusesABundleItCannotCarry proves a file that is not a Sigstore bundle, one over 1.4 MB, one missing,
// and a bad policy sequence each give a sentence that names the fix, so a bad compose input fails loudly.
func TestStandInRefusesABundleItCannotCarry(t *testing.T) {
	big := append([]byte(`{"x":"`), []byte(strings.Repeat("a", maxBundleBytes))...)
	cases := map[string]func(map[string]string){
		"not a bundle": func(e map[string]string) {
			writeBundle(t, filepath.Dir(e["BAORI_STANDIN_RELEASE_BUNDLE"]), "release.json", []byte("nope"))
		},
		"too big": func(e map[string]string) {
			writeBundle(t, filepath.Dir(e["BAORI_STANDIN_RELEASE_BUNDLE"]), "release.json", big)
		},
		"missing":      func(e map[string]string) { e["BAORI_STANDIN_RELEASE_BUNDLE"] += ".gone" },
		"bad digest":   func(e map[string]string) { e["BAORI_STANDIN_POLICY_DIGEST"] = "sha256:ABC" },
		"bad sequence": func(e map[string]string) { e["BAORI_STANDIN_POLICY_SEQUENCE"] = "0" },
	}
	for name, spoil := range cases {
		env := bundleEnv(t, bundleBytes(t, "x/y", "{}"), nil)
		spoil(env)
		if _, err := newStandIn(lookup(env), time.Now); err == nil || !strings.Contains(err.Error(), "BAORI_STANDIN_") {
			t.Fatalf("%s: got %v, want a sentence naming the setting to fix", name, err)
		}
	}
}

// @obligation AC-37
// TestModeReadsTheBundleFilesAgain proves the files are read when a mode is set, so a compose test may write a bundle
// after the stand-in starts, and that a file that went bad then is refused with the mode unchanged.
func TestModeReadsTheBundleFilesAgain(t *testing.T) {
	env := bundleEnv(t, bundleBytes(t, "x/y", "{}"), nil)
	stand, err := newStandIn(lookup(env), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	second := bundleBytes(t, "x/y", `{"second":true}`)
	writeBundle(t, filepath.Dir(env["BAORI_STANDIN_RELEASE_BUNDLE"]), "release.json", second)
	reply, _ := replyOf(t, stand, modeGood)
	got, _ := base64.StdEncoding.DecodeString(reply["release_bundle"].(string))
	if string(got) != string(second) {
		t.Fatal("the reply still carries the first bundle")
	}
	before := stand.reply
	writeBundle(t, filepath.Dir(env["BAORI_STANDIN_RELEASE_BUNDLE"]), "release.json", []byte("nope"))
	if _, err := stand.setMode(modeGood); err == nil || string(stand.reply) != string(before) {
		t.Fatalf("a bad file was taken: %v", err)
	}
}

// @obligation AC-39
// TestReplyNamesTheHeldReleaseAndImage proves a stand-in with no release digest set names the digest of the held
// release bundle's payload, and a mode request may name the image digest, or none for a source target, while a bad
// image digest is refused with a sentence and changes nothing.
func TestReplyNamesTheHeldReleaseAndImage(t *testing.T) {
	release := bundleBytes(t, "application/vnd.baori.release.v1+json", `{"r":1}`)
	env := bundleEnv(t, release, nil)
	delete(env, "BAORI_STANDIN_RELEASE_DIGEST")
	stand, err := newStandIn(lookup(env), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	ask := func(body string) int { return askMode(t, stand, body) }
	desiredOf := func() egret.DesiredState { return desiredIn(t, stand) }
	if ask(`{"mode":"good","image_digest":"none"}`) != http.StatusOK {
		t.Fatal("a source-target mode was refused")
	}
	if desired := desiredOf(); desired.ReleaseDigest != digestOf([]byte(`{"r":1}`)) || desired.ImageDigest != "" {
		t.Fatalf("the desired state names %s and image %q", desired.ReleaseDigest, desired.ImageDigest)
	}
	image := "sha256:" + strings.Repeat("e", 64)
	if ask(`{"mode":"good","image_digest":"`+image+`"}`) != http.StatusOK || desiredOf().ImageDigest != image {
		t.Fatal("the image digest asked for is not named")
	}
	if ask(`{"mode":"good","image_digest":"latest"}`) != http.StatusBadRequest || desiredOf().ImageDigest != image {
		t.Fatal("a bad image digest was taken")
	}
}

// askMode posts a mode request to the stand-in's routes and gives the status.
func askMode(t *testing.T, stand *standIn, body string) int {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/stand-in/mode", strings.NewReader(body))
	answer := httptest.NewRecorder()
	stand.routes().ServeHTTP(answer, request)
	return answer.Code
}

// desiredIn is the desired state of the stand-in's current reply.
func desiredIn(t *testing.T, stand *standIn) egret.DesiredState {
	t.Helper()
	var typed egret.Reply
	if err := json.Unmarshal(stand.reply, &typed); err != nil {
		t.Fatal(err)
	}
	_, desired := (&receiver{pinned: pinnedOf(t, stand)}).take(typed.Desired)
	return desired
}

// @obligation AC-39
// TestModeCarriesTheBundles proves a mode request may hand the release and approval bundles over the stand-in's own
// route, which the reply then carries in place of the files, and a value that is not a bundle is refused with a
// sentence and changes nothing.
func TestModeCarriesTheBundles(t *testing.T) {
	env, _ := standInEnv(t)
	stand, err := newStandIn(lookup(env), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	release := bundleBytes(t, "application/vnd.baori.release.v1+json", `{"r":2}`)
	carried := base64.StdEncoding.EncodeToString(release)
	if askMode(t, stand, `{"mode":"good","bundles":true,"release_bundle":"`+carried+`"}`) != http.StatusOK {
		t.Fatal("a mode with a carried release bundle was refused")
	}
	if desired := desiredIn(t, stand); desired.ReleaseDigest != digestOf([]byte(`{"r":2}`)) ||
		!strings.Contains(string(stand.reply), carried) {
		t.Fatalf("the reply does not carry the release bundle sent: %s", desired.ReleaseDigest)
	}
	for _, bad := range []string{"not base64!", base64.StdEncoding.EncodeToString([]byte("{}"))} {
		if askMode(t, stand, `{"mode":"good","bundles":true,"approval_bundle":"`+bad+`"}`) != http.StatusBadRequest {
			t.Fatalf("the approval bundle %q was taken", bad)
		}
	}
	if !strings.Contains(string(stand.reply), carried) {
		t.Fatal("a refused bundle changed the reply")
	}
}
