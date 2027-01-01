package egretpins

import (
	"crypto"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/location"
)

// GateKeysSetting holds the keys Egret signs gate requests with: a JSON list of one or two {kid, alg, pub}, two only
// while the customer replaces one by the other.
const GateKeysSetting = "BAORI_EGRET_GATE_KEYS"

// maxGateKeys is one key, and a second while a rotation overlaps.
const maxGateKeys = 2

// gateKeyRecord is one published gate key: its id, its scheme and its public key as base64url of its SPKI DER.
type gateKeyRecord struct {
	KID string `json:"kid"`
	Alg string `json:"alg"`
	Pub string `json:"pub"`
}

// GateKeys pins the keys Egret signs gate requests with. With none set Egret may ask the gate nothing. A key is used
// for the gate alone, so one that is also a key Egret signs its documents with, or a key the trust policy in force
// lists for a person or for CI, stops the start, as does a third key or one that does not read. Every refusal names
// the setting and never a key.
func GateKeys(env func(string) string, pinned egret.Pinned, policy contract.TrustPolicy) (
	location.GateKeys, error,
) {
	published := egret.Secret(env, GateKeysSetting)
	if published == "" {
		return location.GateKeys{}, nil
	}
	keys, err := gateKeysOf(published)
	if err != nil {
		return location.GateKeys{}, fmt.Errorf("%s cannot be used: %w", GateKeysSetting, err)
	}
	for _, other := range pinned.Known() {
		if keys.Holds(plainKey(other.Public)) {
			return location.GateKeys{}, fmt.Errorf("%s names a key Egret also signs its documents with. The gate needs "+
				"a key of its own; copy it from Egret again", GateKeysSetting)
		}
	}
	for _, entry := range listed(policy) {
		if public, err := location.PolicyKey(entry); err == nil && keys.Holds(public) {
			return location.GateKeys{}, fmt.Errorf("%s names a key the trust policy also lists. The gate needs a key of "+
				"its own; copy it from Egret again", GateKeysSetting)
		}
	}
	return keys, nil
}

// listed are the keys a trust policy lists: those of its people, and those its CI identities sign with.
func listed(policy contract.TrustPolicy) []contract.TrustPolicyKeysItem {
	keys := slices.Clone(policy.Keys)
	for _, identity := range policy.CIIdentities {
		if identity.PublicKey != nil {
			keys = append(keys, contract.TrustPolicyKeysItem{PublicKey: *identity.PublicKey})
		}
	}
	return keys
}

func gateKeysOf(published string) (location.GateKeys, error) {
	var records []gateKeyRecord
	if json.Unmarshal([]byte(published), &records) != nil {
		return location.GateKeys{}, errors.New("it is not a JSON list of {kid, alg, pub}; copy it from Egret again")
	}
	if len(records) == 0 || len(records) > maxGateKeys {
		return location.GateKeys{}, errors.New("it holds one key, or two while you replace one by the other")
	}
	keys := make([]dsse.Key, 0, len(records))
	var held location.GateKeys
	for _, record := range records {
		key, err := record.key()
		if err != nil {
			return location.GateKeys{}, err
		}
		if held.Holds(key.Public) {
			return location.GateKeys{}, errors.New("it names one key twice")
		}
		keys = append(keys, key)
		if held, err = location.NewGateKeys(keys...); err != nil {
			return location.GateKeys{}, errors.New("each key is an ECDSA P-256 key with a kid of its own")
		}
	}
	return held, nil
}

func (r gateKeyRecord) key() (dsse.Key, error) {
	der, err := base64.RawURLEncoding.DecodeString(r.Pub)
	if err != nil || r.KID == "" || r.Alg != string(dsse.SchemeECDSAP256SHA256) {
		return dsse.Key{}, fmt.Errorf("a key needs a kid, the alg %s and its public key in base64url",
			dsse.SchemeECDSAP256SHA256)
	}
	public, err := egret.ParsePublicKey(der)
	if err != nil {
		return dsse.Key{}, errors.New("a key is not a public key; copy it from Egret again")
	}
	return dsse.Key{ID: r.KID, Scheme: dsse.SchemeECDSAP256SHA256, Public: public}, nil
}

// plainKey is the public key behind a pinned key: a key of Egret's long-lived records holds it in its SPKI form.
func plainKey(public crypto.PublicKey) crypto.PublicKey {
	lock, ok := public.(cryptojob.PublicKey)
	if !ok {
		return public
	}
	plain, err := egret.ParsePublicKey(lock.Bytes)
	if err != nil {
		return nil
	}
	return plain
}
