package dsse_test

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// twoLockKit is packages/contract/conformance/signing/two-locks/cases.json, the vectors Node's twolock.ts runs too.
type twoLockKit struct {
	Keys     []twolock.KeyRecord `json:"keys"`
	Cases    []twoLockCase       `json:"cases"`
	Requests []struct {
		Name    string `json:"name"`
		Want    string `json:"want"`
		KeyID   string `json:"kid"`
		Payload string `json:"payload"`
		Sig     struct {
			KeyID string `json:"keyid"`
			Sig   string `json:"sig"`
		} `json:"sig"`
	} `json:"requests"`
}

// twoLockCase is one envelope case of the kit: the verdict, the generation that passes and the time of the check.
type twoLockCase struct {
	Name        string          `json:"name"`
	PayloadType string          `json:"payload_type"`
	Want        string          `json:"want"`
	Generation  string          `json:"generation"`
	Covers      string          `json:"covers"`
	Now         time.Time       `json:"now"`
	Envelope    json.RawMessage `json:"envelope"`
}

func readTwoLockKit(t *testing.T) (*dsse.KeySet, twoLockKit) {
	t.Helper()
	data, err := os.ReadFile("../../../packages/contract/conformance/signing/two-locks/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var kit twoLockKit
	if err := json.Unmarshal(data, &kit); err != nil {
		t.Fatal(err)
	}
	set, err := dsse.LockKeySet(kit.Keys)
	if err != nil || len(kit.Cases) < 12 || len(kit.Requests) == 0 {
		t.Fatalf("the kit holds %d cases, %d requests and keys that read as %v", len(kit.Cases), len(kit.Requests), err)
	}
	return set, kit
}

// sigstoreBundle wraps an envelope in a Sigstore bundle v0.3, as the TypeScript dsseBundleOf writes it.
func sigstoreBundle(t *testing.T, env json.RawMessage) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"mediaType": dsse.BundleMediaType, "dsseEnvelope": env})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// @obligation AC-27
// TestAC27TheTwoLockCasesPassInGoThroughDSSE runs every two-lock case of the shared kit through the DSSE verifier,
// VerifyLocks and VerifyBundleAt under the kit's key records; Node runs the same file through twolock.ts. Every
// verdict and every passing generation must match.
func TestAC27TheTwoLockCasesPassInGoThroughDSSE(t *testing.T) {
	set, kit := readTwoLockKit(t)
	for _, c := range kit.Cases {
		t.Run(c.Name, func(t *testing.T) { checkTwoLockCase(t, set, c) })
	}
}

// checkTwoLockCase gives one case its verdict through VerifyLocks, the Verifier and VerifyBundleAt.
func checkTwoLockCase(t *testing.T, set *dsse.KeySet, c twoLockCase) {
	t.Helper()
	pt := dsse.PayloadType(c.PayloadType)
	payload, generation, err := dsse.VerifyLocks(c.Envelope, pt, set, c.Now)
	_, verifierErr := dsse.NewVerifierAt(set, func() time.Time { return c.Now }).Verify(c.Envelope, pt)
	_, keyIDs, bundleErr := dsse.VerifyBundleAt(sigstoreBundle(t, c.Envelope), set, c.PayloadType, c.Now)
	if c.Want != "pass" {
		if err == nil || verifierErr == nil || bundleErr == nil {
			t.Fatalf("%s: passed as %q (%v, %v), want refused", c.Covers, generation, verifierErr, bundleErr)
		}
		return
	}
	if err != nil || verifierErr != nil || bundleErr != nil || generation != c.Generation || len(payload) == 0 {
		t.Fatalf("%s: gave %q %v %v %v, want %s", c.Covers, generation, err, verifierErr, bundleErr, c.Generation)
	}
	locksOfGeneration(t, set, keyIDs, c.Generation)
}

// locksOfGeneration fails unless keyIDs are one lock each of the suite, all of generation.
func locksOfGeneration(t *testing.T, set *dsse.KeySet, keyIDs []string, generation string) {
	t.Helper()
	if len(keyIDs) != len(twolock.Required()) {
		t.Fatalf("the locks %v are not one per suite lock", keyIDs)
	}
	for i, id := range keyIDs {
		k, ok := set.ByID(cryptojob.KeyID(id))
		if !ok || k.Generation != generation || k.Algorithm != twolock.Required()[i] {
			t.Fatalf("lock %s is not the %s lock of generation %s", id, twolock.Required()[i], generation)
		}
	}
}

// @obligation AC-27
// TestAC27RequestCasesStayOneECDSALock runs the kit's signing.request cases: a request keeps its one ECDSA P-256
// lock (D170), and an ML-DSA key is refused for it.
func TestAC27RequestCasesStayOneECDSALock(t *testing.T) {
	set, kit := readTwoLockKit(t)
	for _, c := range kit.Requests {
		key, ok := set.ByID(cryptojob.KeyID(c.KeyID))
		payload, payloadErr := base64.StdEncoding.DecodeString(c.Payload)
		sig, sigErr := base64.StdEncoding.DecodeString(c.Sig.Sig)
		if !ok || payloadErr != nil || sigErr != nil {
			t.Fatalf("%s: the case does not read", c.Name)
		}
		err := cryptojob.VerifyRequest(key, payload, cryptojob.Signature{KeyID: cryptojob.KeyID(c.Sig.KeyID), Value: sig})
		if (c.Want == "pass") != (err == nil) {
			t.Errorf("%s: gave %v, want %s", c.Name, err, c.Want)
		}
	}
}
