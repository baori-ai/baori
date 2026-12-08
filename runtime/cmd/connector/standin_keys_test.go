package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// standInKeys are the stand-in Egret's statement key generation as the compose proof hands it out: the ECDSA P-256
// statement key and the ML-DSA-65 lock of its generation for the stand-in, the statement key's PKIX DER for the
// document key secret, and the generation's key records the connector pins, so the two agree on both locks.
type standInKeys struct {
	documentKey, lockKey, documentDER, records string
	generation                                 twolock.Generation
}

// newStandInKeys makes a fresh statement key generation for the compose proof.
func newStandInKeys() (standInKeys, error) {
	document, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return standInKeys{}, err
	}
	documentKey, _ := egret.MarshalKey(document)
	documentDER, _ := x509.MarshalPKIXPublicKey(document.Public())
	lock := cryptojob.FromECDSA(document, string(cryptojob.FromECDSAPublic(&document.PublicKey, "").ID))
	pq, private, err := cryptojob.NewSigningKey(suite.JobSignLongLived, cryptojob.AlgMLDSA65, lock.Generation(), nil)
	if err != nil {
		return standInKeys{}, err
	}
	generation := twolock.Generation{ID: lock.Generation(), Keys: []cryptojob.PrivateKey{lock, pq}}
	records, err := json.Marshal(generation.Records(time.Now().Add(-time.Hour)))
	if err != nil {
		return standInKeys{}, err
	}
	return standInKeys{
		documentKey: documentKey, lockKey: base64.StdEncoding.EncodeToString(private),
		documentDER: base64.StdEncoding.EncodeToString(documentDER), records: string(records), generation: generation,
	}, nil
}

// env is the compose environment that hands the keys to the stand-in and the connector.
func (k standInKeys) env() []string {
	return []string{
		"BAORI_TEST_STANDIN_DOCUMENT_KEY=" + k.documentKey,
		"BAORI_TEST_STANDIN_LOCK_KEY=" + k.lockKey,
		"BAORI_TEST_EGRET_KEY_RECORDS=" + k.records,
	}
}
