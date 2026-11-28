package licence

import (
	"crypto"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// TestKeys is the setting a test hands its own public keys by, in the keys.json shape. It is honoured only in a test
// binary: a guard, baori ship and baori deploy always read the keys compiled in.
const TestKeys = "BAORI_LICENCE_TEST_KEYS"

// shipped is the public half of each store agent's Eliyce licence key. The repository ships every value empty, so
// every licence check refuses with licence_key_unset until the owner fills them (node scripts/deploy-pin.mjs fill).
//
//go:embed keys.json
var shipped []byte

// KeyEntry is one store agent's licence key as keys.json holds it: the key id the envelope names, the scheme the key
// signs with, and the standard base64 of its PKIX DER public key.
type KeyEntry struct {
	KeyID     string `json:"key_id"`
	Scheme    string `json:"scheme"`
	PublicKey string `json:"public_key"`
}

// KeyFile is keys.json: one entry per store agent, by the store agent's name.
type KeyFile struct {
	Format int                 `json:"format"`
	Keys   map[string]KeyEntry `json:"keys"`
}

// keysOf reads the key file: a test's own keys when a test binary sets TestKeys, else the keys compiled in. A file
// that does not read is no keys, so every check refuses.
func keysOf(env func(string) string) KeyFile {
	raw := shipped
	if env != nil && testing.Testing() {
		if own := env(TestKeys); own != "" {
			raw = []byte(own)
		}
	}
	var file KeyFile
	if json.Unmarshal(raw, &file) != nil {
		return KeyFile{}
	}
	return file
}

// StoreAgents names every store agent keys.json lists. Only these agents read a licence; the customer's own agents
// never do.
func (f KeyFile) StoreAgents() []string {
	names := make([]string, 0, len(f.Keys))
	for name := range f.Keys {
		names = append(names, name)
	}
	return names
}

// key is the store agent's trusted licence key, and false when its entry is missing, empty or does not parse.
func (f KeyFile) key(agent string) (dsse.Key, bool) {
	entry, ok := f.Keys[agent]
	if !ok || entry.KeyID == "" || entry.PublicKey == "" {
		return dsse.Key{}, false
	}
	public, ok := parsed(entry.PublicKey)
	scheme := dsse.Scheme(entry.Scheme)
	if !ok || !dsse.Fits(public, scheme) {
		return dsse.Key{}, false
	}
	return dsse.Key{ID: entry.KeyID, Scheme: scheme, Public: public}, true
}

func parsed(text string) (crypto.PublicKey, bool) {
	der, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(der) == 0 {
		return nil, false
	}
	public, err := egret.ParsePublicKey(der)
	return public, err == nil
}
