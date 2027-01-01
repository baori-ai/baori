package egretpins

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

func gateRecord(t *testing.T, kid string, key *ecdsa.PrivateKey) gateKeyRecord {
	t.Helper()
	return gateKeyRecord{KID: kid, Alg: "ecdsa-p256-sha256", Pub: base64.RawURLEncoding.EncodeToString(derOf(t, key))}
}

func gateEnv(t *testing.T, records ...gateKeyRecord) func(string) string {
	t.Helper()
	raw, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	return envFrom(map[string]string{GateKeysSetting: string(raw)})
}

// refusedGateKeys fails unless the setting is refused with this reason, by its name.
func refusedGateKeys(t *testing.T, reason string, env func(string) string, pinned egret.Pinned,
	policy ...contract.TrustPolicyKeysItem,
) {
	t.Helper()
	_, err := GateKeys(env, pinned, contract.TrustPolicy{Keys: policy})
	if err == nil || !strings.Contains(err.Error(), GateKeysSetting) || !strings.Contains(err.Error(), reason) {
		t.Errorf("got %v, want a refusal of %s for %q", err, GateKeysSetting, reason)
	}
}

func TestOneOrTwoGateKeysArePinnedAndNoneTrustsNobody(t *testing.T) {
	one, two := newKey(t), newKey(t)
	none, err := GateKeys(envFrom(nil), egret.Pinned{}, contract.TrustPolicy{})
	if err != nil || none.Holds(one.Public()) {
		t.Fatalf("no setting pinned a key (%v)", err)
	}
	pair := gateEnv(t, gateRecord(t, "a", one), gateRecord(t, "b", two))
	both, err := GateKeys(pair, egret.Pinned{}, contract.TrustPolicy{})
	if err != nil || !both.Holds(one.Public()) || !both.Holds(two.Public()) || both.Holds(newKey(t).Public()) {
		t.Fatalf("two keys were not pinned (%v)", err)
	}
}

// @obligation AC-76
func TestAC76AGateKeyThatIsNoKeyOfItsOwnIsRefusedNamingTheSetting(t *testing.T) {
	one := newKey(t)
	good := gateRecord(t, "a", one)
	other, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rsa := gateKeyRecord{KID: "a", Alg: "rsa-pss-sha256", Pub: good.Pub}
	refusedGateKeys(t, "not a JSON list", envFrom(map[string]string{GateKeysSetting: "{}"}), egret.Pinned{})
	refusedGateKeys(t, "one key, or two", gateEnv(t), egret.Pinned{})
	refusedGateKeys(t, "one key, or two", gateEnv(t, good, good, good), egret.Pinned{})
	refusedGateKeys(t, "one key twice", gateEnv(t, good, gateRecord(t, "b", one)), egret.Pinned{})
	refusedGateKeys(t, "kid of its own", gateEnv(t, good, gateRecord(t, "a", newKey(t))), egret.Pinned{})
	refusedGateKeys(t, "kid of its own", gateEnv(t, gateRecord(t, "a", other)), egret.Pinned{})
	refusedGateKeys(t, "needs a kid", gateEnv(t, gateRecord(t, "", one)), egret.Pinned{})
	refusedGateKeys(t, "needs a kid", gateEnv(t, rsa), egret.Pinned{})
	refusedGateKeys(t, "not a public key", gateEnv(t, gateKeyRecord{KID: "a", Alg: good.Alg, Pub: "AAAA"}), egret.Pinned{})
	refusedGateKeys(t, "trust policy also lists", gateEnv(t, good), egret.Pinned{}, contract.TrustPolicyKeysItem{
		PublicKey: base64.StdEncoding.EncodeToString(derOf(t, one)),
	})
}

// @obligation AC-76
func TestAC76AKeyEgretSignsItsDocumentsWithIsNoGateKeyWhicheverWayItIsPinned(t *testing.T) {
	one := newKey(t)
	documents, err := Pinned(envFrom(map[string]string{
		"BAORI_EGRET_" + "DOCUMENT_KEY": base64.StdEncoding.EncodeToString(derOf(t, one)),
	}))
	if err != nil {
		t.Fatal(err)
	}
	refusedGateKeys(t, "signs its documents with", gateEnv(t, gateRecord(t, "a", one)), documents)
	raw := records(t)
	locked, err := Pinned(envFrom(map[string]string{KeyRecordsSetting: raw}))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, key := range locked.Known() {
		public, ok := plainKey(key.Public).(*ecdsa.PublicKey)
		if !ok || public.Curve != elliptic.P256() {
			continue
		}
		der, err := x509.MarshalPKIXPublicKey(public)
		if err != nil {
			t.Fatal(err)
		}
		found = true
		refusedGateKeys(t, "signs its documents with", gateEnv(t, gateKeyRecord{
			KID: "a", Alg: "ecdsa-p256-sha256", Pub: base64.RawURLEncoding.EncodeToString(der),
		}), locked)
	}
	if !found {
		t.Fatal("the published records hold no P-256 key, so nothing was compared")
	}
	if _, err := GateKeys(gateEnv(t, gateRecord(t, "a", newKey(t))), locked, contract.TrustPolicy{}); err != nil {
		t.Fatalf("a key of its own beside the published records was refused: %v", err)
	}
}
