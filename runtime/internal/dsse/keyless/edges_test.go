package keyless_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
)

func signedPayload(t *testing.T, payload []byte) []byte {
	t.Helper()
	signer, err := dsse.NewSigner("root-signer", dsse.SchemeECDSAP256SHA256, kitPrivate(t, "root-signer"))
	if err != nil {
		t.Fatalf("building the signer: %v", err)
	}
	raw, err := signer.Sign(dsse.PayloadTypeC9TrustedRoot, payload)
	if err != nil {
		t.Fatalf("signing: %v", err)
	}
	return raw
}

func rootWithSigners(t *testing.T, signers []map[string]string) *keyless.TrustedRoot {
	t.Helper()
	var file map[string]any
	if err := json.Unmarshal(readKitFile(t, "roots/current.json"), &file); err != nil {
		t.Fatalf("reading the kit root: %v", err)
	}
	file["signers"] = signers
	raw, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	root, err := keyless.LoadTrustedRoot(raw)
	if err != nil {
		t.Fatalf("loading a root: %v", err)
	}
	return root
}

func TestARefreshThatDoesNotReadIsOlder(t *testing.T) {
	current := loadRoot(t, "roots/current.json")
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	for name, payload := range map[string]string{
		"not an object":       `[1]`,
		"not strict base64":   `{"trusted_root":"%%%"}`,
		"no root in the file": `{"trusted_root":""}`,
	} {
		if _, err := current.Refresh(signedPayload(t, []byte(payload)), now); codeOf(t, err) !=
			string(dsse.CodeTrustedRootOlder) {
			t.Errorf("%s: got %v, want trusted-root-older", name, err)
		}
	}
}

func TestARootWhoseSignersDoNotReadTakesNoRefresh(t *testing.T) {
	var file map[string]any
	if err := json.Unmarshal(readKitFile(t, "roots/current.json"), &file); err != nil {
		t.Fatal(err)
	}
	signers, _ := file["signers"].([]any)
	good, _ := signers[0].(map[string]any)
	entry := map[string]string{}
	for k, v := range good {
		entry[k], _ = v.(string)
	}
	broken := map[string]string{"keyid": "k", "scheme": "ecdsa-p256-sha256", "public_key": "x"}
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	offered := offer(t, "root-signer", rootFile(t, 3, "2028-11-25T00:00:00Z"))
	for name, list := range map[string][]map[string]string{
		"an unreadable key": {broken},
		"one key twice":     {entry, entry},
	} {
		if _, err := rootWithSigners(t, list).Refresh(offered, now); codeOf(t, err) !=
			string(dsse.CodeTrustedRootOlder) {
			t.Errorf("%s: got %v, want trusted-root-older", name, err)
		}
	}
}

func TestABundleWithTwoSignaturesIsChangedBytes(t *testing.T) {
	var bundle map[string]any
	if err := json.Unmarshal(readKitFile(t, provenance), &bundle); err != nil {
		t.Fatal(err)
	}
	env, _ := bundle["dsseEnvelope"].(map[string]any)
	sigs, _ := env["signatures"].([]any)
	env["signatures"] = append(sigs, sigs[0])
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	root := loadRoot(t, "roots/current.json")
	_, err = keyless.NewVerifier(root, pinned(), nil).Verify(raw, inToto)
	if code := codeOf(t, err); code != string(dsse.CodeChangedBytes) {
		t.Fatalf("got %q, want changed-bytes", code)
	}
}
