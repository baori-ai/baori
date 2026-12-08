package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/auditfeed"
)

// @obligation AC-22
// TestAC22TheStandInSaysWhetherTheConfirmationVerifies proves /stand-in/audit's verified: a confirmation signed by the
// enrolled server key verifies; one signed by another key, one with no signature, and no enrolled key do not.
func TestAC22TheStandInSaysWhetherTheConfirmationVerifies(t *testing.T) {
	server, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	signed := func(key *ecdsa.PrivateKey) json.RawMessage {
		c := egret.AuditConfirmation{
			ContractVersion: egret.AuditBatchVersion, Company: standInCompany, LastSequence: 2,
			LastHash: "ab", Signature: "",
		}
		signature, err := cryptojob.SignRequest(cryptojob.FromECDSA(key, ""), auditfeed.ConfirmationBytes(c))
		if err != nil {
			t.Fatal(err)
		}
		c.Signature = base64.RawURLEncoding.EncodeToString(signature.Value)
		raw, _ := json.Marshal(c)
		return raw
	}
	enrolled := &dsse.Key{Public: &server.PublicKey}
	if !verified(enrolled, signed(server)) {
		t.Fatal("a confirmation signed by the server key did not verify")
	}
	unsigned, _ := json.Marshal(egret.AuditConfirmation{ContractVersion: egret.AuditBatchVersion, LastSequence: 2})
	if verified(enrolled, signed(other)) || verified(enrolled, unsigned) || verified(nil, signed(server)) ||
		verified(enrolled, nil) {
		t.Fatal("a confirmation the enrolled key did not sign verified")
	}
}
