// Package licencetest makes store agent licences for tests: a licence key generation (both long-lived locks) made for
// each test, its public half in the keys.json shape a test hands the check through licence.TestKeys, and licences
// signed with both locks. No private key leaves the test that made it.
package licencetest

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
)

// Kit is one store agent's licence key generation made for one test.
type Kit struct {
	Agent string
	KeyID string
	keys  twolock.Generation
}

// New makes a fresh licence key generation for the store agent: one key per long-lived lock of the crypto suite.
func New(tb testing.TB, agent string) Kit {
	tb.Helper()
	id := "eliyce-licence-" + agent
	keys, err := twolock.NewGeneration(id, nil)
	Check(tb, err)
	return Kit{Agent: agent, KeyID: id, keys: keys}
}

// Keys is the key file trusting the kit's key generation for its agent: its first lock as scheme and public key,
// the others as key records.
func (k Kit) Keys(tb testing.TB) licence.KeyFile {
	tb.Helper()
	records := k.keys.Records(time.Time{})
	if len(records) == 0 {
		tb.Fatal("the kit holds no keys")
		return licence.KeyFile{}
	}
	first := k.keys.Keys[0].Public()
	entry := licence.KeyEntry{
		KeyID: k.KeyID, Scheme: first.Algorithm, PublicKey: base64.StdEncoding.EncodeToString(first.Bytes),
		Locks: records[1:],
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

// Sign signs the licence as a DSSE envelope with the licence payload type under both locks of the kit's keys.
func (k Kit) Sign(tb testing.TB, doc contract.Licence) []byte {
	tb.Helper()
	payload, err := json.Marshal(doc)
	Check(tb, err)
	envelope, err := twolock.SignEnvelope(k.keys, string(dsse.PayloadTypeLicence), payload)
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
