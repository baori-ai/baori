// Package licencetest makes store agent licences for tests: a key pair made for each test, its public half in the
// keys.json shape a test hands the check through licence.TestKeys, and licences signed with it. No private key leaves
// the test that made it.
package licencetest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
)

// Kit is one store agent's licence key made for one test.
type Kit struct {
	Agent string
	KeyID string
	key   *ecdsa.PrivateKey
}

// New makes a fresh P-256 licence key for the store agent.
func New(tb testing.TB, agent string) Kit {
	tb.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	Check(tb, err)
	return Kit{Agent: agent, KeyID: "eliyce-licence-" + agent, key: key}
}

// Keys is the key file trusting the kit's public key for its agent.
func (k Kit) Keys(tb testing.TB) licence.KeyFile {
	tb.Helper()
	der, err := x509.MarshalPKIXPublicKey(&k.key.PublicKey)
	Check(tb, err)
	entry := licence.KeyEntry{
		KeyID: k.KeyID, Scheme: string(dsse.SchemeECDSAP256SHA256), PublicKey: base64.StdEncoding.EncodeToString(der),
	}
	return licence.KeyFile{Format: 1, Keys: map[string]licence.KeyEntry{k.Agent: entry}}
}

// KeysJSON is Keys as the text a test sets licence.TestKeys to.
func (k Kit) KeysJSON(tb testing.TB) string {
	tb.Helper()
	raw, err := json.Marshal(k.Keys(tb))
	Check(tb, err)
	return string(raw)
}

// Licence is a licence for the agent issued at issued, ending 30 days on and renewed 7 days on, with the account
// state, naming the kit's key.
func (k Kit) Licence(issued time.Time, state string) contract.Licence {
	return contract.Licence{
		SchemaVersion: "1.0.0", DocType: "baori.licence", StoreAgentID: contract.Name(k.Agent),
		AccountID: "acct_test", AccountState: state, KeyID: contract.KeyId(k.KeyID),
		IssuedAt:   stamp(issued),
		ExpiresAt:  stamp(issued.Add(licence.MaxDays * 24 * time.Hour)),
		RenewAfter: stamp(issued.Add(licence.RenewDays * 24 * time.Hour)),
	}
}

func stamp(at time.Time) contract.UtcTime {
	return contract.UtcTime(at.UTC().Format(time.RFC3339))
}

// Sign signs the licence as a DSSE envelope with the licence payload type under the kit's key.
func (k Kit) Sign(tb testing.TB, doc contract.Licence) []byte {
	tb.Helper()
	signer, err := dsse.NewSigner(k.KeyID, dsse.SchemeECDSAP256SHA256, k.key)
	Check(tb, err)
	payload, err := json.Marshal(doc)
	Check(tb, err)
	envelope, err := signer.Sign(dsse.PayloadTypeLicence, payload)
	Check(tb, err)
	return envelope
}

// Hold writes the signed licence as the agent's file in dir, as Egret's renewal would, and gives dir.
func (k Kit) Hold(tb testing.TB, dir string, doc contract.Licence) string {
	tb.Helper()
	Check(tb, os.WriteFile(filepath.Join(dir, k.Agent+".json"), k.Sign(tb, doc), 0o600))
	return dir
}

// Env is the settings a guard reads the kit's licence by: the licence folder and the kit's keys as the test keys.
func (k Kit) Env(tb testing.TB, dir string) func(string) string {
	tb.Helper()
	settings := map[string]string{licence.LicenceDir: dir, licence.TestKeys: k.KeysJSON(tb)}
	return func(name string) string { return settings[name] }
}

// Check fails the test at once on an error.
func Check(tb testing.TB, err error) {
	tb.Helper()
	if err != nil {
		tb.Fatal(err)
	}
}
