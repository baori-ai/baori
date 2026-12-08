// Package egretpins reads the keys the connector pins from its settings: Egret's long-lived key records, or its
// document key and root key, and the customer's cosign image key.
package egretpins

import (
	"cmp"
	"crypto"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// The key ids Egret's document key and root key are pinned under when no setting names them.
const (
	DefaultKid     = "egret-1"
	DefaultRootKid = "egret-root"
)

// ImageKey reads the customer's cosign public key as a key record of the jobs. With none set it is the zero key, and
// every verify-image is refused.
func ImageKey(pemText string) (cryptojob.PublicKey, error) {
	if pemText == "" {
		return cryptojob.PublicKey{}, nil
	}
	return imagesig.ParseKey([]byte(pemText))
}

// Pinned pins Egret's keys. When Egret publishes its long-lived key records (BAORI_EGRET_KEY_RECORDS, a JSON list
// of {kid, alg, pub, generation, validFrom}), its documents verify by generation under both locks (FR-48). Otherwise
// it pins Egret's document key under its key id with the scheme its key entry declares, the one-signature rule of an
// Egret that publishes no records yet; a customer's and a person's own keys stay plain pins everywhere (C4). The root
// key that alone may rotate the set is pinned when one is set. The scheme is ecdsa-p256-sha256 unless
// BAORI_EGRET_DOCUMENT_SCHEME names another; a key that does not fit stops the connector with the unsupported-key
// sentence.
func Pinned(env func(string) string) (egret.Pinned, error) {
	scheme := dsse.Scheme(cmp.Or(env("BAORI_EGRET_DOCUMENT_SCHEME"), string(dsse.SchemeECDSAP256SHA256)))
	var root *dsse.Key
	if encoded := egret.Secret(env, "BAORI_EGRET_ROOT_KEY"); encoded != "" {
		public, err := publicOf(encoded)
		if err != nil {
			return egret.Pinned{}, err
		}
		root = &dsse.Key{ID: cmp.Or(env("BAORI_EGRET_ROOT_KID"), DefaultRootKid), Scheme: scheme, Public: public}
	}
	if published := egret.Secret(env, KeyRecordsSetting); published != "" {
		return lockedPins(root, published)
	}
	document, err := publicOf(egret.Secret(env, "BAORI_EGRET_DOCUMENT_KEY"))
	if err != nil {
		return egret.Pinned{}, err
	}
	kid := cmp.Or(env("BAORI_EGRET_DOCUMENT_KID"), DefaultKid)
	pinned, err := egret.NewPinnedKeys(root, dsse.Key{ID: kid, Scheme: scheme, Public: document})
	if err != nil {
		return egret.Pinned{}, fmt.Errorf("the pinned Egret keys are refused: %s", refusalSentence(err))
	}
	return pinned, nil
}

// KeyRecordsSetting holds Egret's published long-lived key records.
const KeyRecordsSetting = "BAORI_EGRET_KEY_RECORDS"

// lockedPins pins Egret's key records, so only a whole generation passes.
func lockedPins(root *dsse.Key, published string) (egret.Pinned, error) {
	var records []twolock.KeyRecord
	if err := json.Unmarshal([]byte(published), &records); err != nil {
		return egret.Pinned{}, fmt.Errorf("%s is not a JSON list of Egret's key records; copy it from Egret again",
			KeyRecordsSetting)
	}
	pinned, err := egret.NewPinnedLocks(root, records)
	if err != nil {
		return egret.Pinned{}, fmt.Errorf("the pinned Egret keys are refused: %s", refusalSentence(err))
	}
	return pinned, nil
}

func refusalSentence(err error) string {
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		return refusal.Sentence()
	}
	return err.Error()
}

func publicOf(encoded string) (crypto.PublicKey, error) {
	if encoded == "" {
		return nil, errors.New("set BAORI_EGRET_DOCUMENT_KEY to Egret's document public key as base64 of its PKIX DER")
	}
	der, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("an Egret key is not base64: %w", err)
	}
	return egret.ParsePublicKey(der)
}
