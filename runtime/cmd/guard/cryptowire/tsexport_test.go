package cryptowire

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// tsStatement is the fixture packages/baori/test/cli-crypto-export-keys.test.ts writes: the statement the CLI signs
// through the presence helper (a P-256 DER signature over the exact PAE bytes), the key's SPKI and the file name and
// time it names.
type tsStatement struct {
	KeyID     string `json:"keyid"`
	PublicKey string `json:"publicKey"`
	Name      string `json:"name"`
	At        string `json:"at"`
	Statement string `json:"statement"`
}

// tsStatementFile is where the fixture lives: beside the signing kit, the folder that may hold a public key.
const tsStatementFile = "../../../../packages/contract/conformance/signing/export-statement/statement.json"

// tsPerson is the person the fixture's presence key belongs to in the trust policy.
const tsPerson = "ada"

// @obligation AC-60
// The key export reads exactly the statement baori crypto:export-keys signs, under the trust policy's strict
// presence key, and binds it to its file name and time.
func TestATSSignedExportStatementVerifiesUnderThePolicyPresenceKey(t *testing.T) {
	body, err := os.ReadFile(tsStatementFile)
	if err != nil {
		t.Fatal(err)
	}
	var f tsStatement
	if err := json.Unmarshal(body, &f); err != nil {
		t.Fatal(err)
	}
	at, err := time.Parse(time.RFC3339Nano, f.At)
	if err != nil {
		t.Fatal(err)
	}
	var envelope dsse.Envelope
	if err := json.Unmarshal([]byte(f.Statement), &envelope); err != nil ||
		envelope.PayloadType != string(ExportStatementType) {
		t.Fatalf("the CLI signs payload type %q, not %s: %v", envelope.PayloadType, ExportStatementType, err)
	}
	policy := contract.TrustPolicy{Keys: []contract.TrustPolicyKeysItem{{
		Algorithm: "ecdsa-p256-sha256", KeyID: contract.Digest(f.KeyID), PublicKey: f.PublicKey,
		Scope: []string{chain.ScopeStrict}, Presence: true, Person: tsPerson,
	}}}
	verify := PolicyPresence(func() (contract.TrustPolicy, bool) { return policy, true })
	w := started(t, Config{Now: func() time.Time { return at.Add(time.Minute) }})
	who, err := w.Bound(f.Name, verify)([]byte(f.Statement))
	if err != nil || who != tsPerson {
		t.Fatalf("the CLI's statement gave %q %v", who, err)
	}
	if _, err := w.Bound("other-"+f.Name, verify)([]byte(f.Statement)); !errors.Is(err, ErrStatement) {
		t.Fatalf("the statement for another name gave %v", err)
	}
	late := started(t, Config{Now: func() time.Time { return at.Add(time.Hour) }})
	if _, err := late.Bound(f.Name, verify)([]byte(f.Statement)); !errors.Is(err, ErrStatement) {
		t.Fatalf("a stale statement gave %v", err)
	}
}
