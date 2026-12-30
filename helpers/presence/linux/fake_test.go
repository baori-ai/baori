package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/asn1"
	"testing"

	"github.com/miekg/pkcs11"
)

const (
	rightPIN = "493817"
	present  = pkcs11.CKF_TOKEN_INITIALIZED
)

// token is one hardware key of the stand-in library.
type token struct {
	key         *ecdsa.PrivateKey
	flags       uint
	slotFlags   uint
	curve       asn1.ObjectIdentifier
	touch       []byte
	alwaysAsks  bool
	publicOnly  bool
	signs       func(digest []byte) ([]byte, error)
	logins      []uint
	signedTimes int
}

// fakeLibrary stands in for a PKCS#11 library. A session is the slot plus one, and an object is its class plus one.
type fakeLibrary struct {
	tokens []*token
	class  uint
	fails  map[string]error
}

func newToken(t *testing.T) *token {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	made := &token{key: key, flags: present, slotFlags: pkcs11.CKF_HW_SLOT, touch: []byte{touchAlways}}
	made.curve = asn1.ObjectIdentifier{1, 2, 840, 10045, 3, 1, 7}
	made.signs = func(digest []byte) ([]byte, error) {
		r, s, err := ecdsa.Sign(rand.Reader, key, digest)
		if err != nil {
			return nil, err
		}
		return append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...), nil
	}
	return made
}

func (fake *fakeLibrary) of(session pkcs11.SessionHandle) *token { return fake.tokens[session-1] }

func (fake *fakeLibrary) Initialize(...pkcs11.InitializeOption) error {
	return fake.fails["Initialize"]
}

func (fake *fakeLibrary) Finalize() error { return nil }

func (fake *fakeLibrary) GetSlotList(bool) ([]uint, error) {
	slots := []uint{}
	for slot := range fake.tokens {
		slots = append(slots, uint(slot))
	}
	return slots, fake.fails["GetSlotList"]
}

func (fake *fakeLibrary) GetSlotInfo(slot uint) (pkcs11.SlotInfo, error) {
	return pkcs11.SlotInfo{Flags: fake.tokens[slot].slotFlags}, fake.fails["GetSlotInfo"]
}

func (fake *fakeLibrary) GetTokenInfo(slot uint) (pkcs11.TokenInfo, error) {
	return pkcs11.TokenInfo{Flags: fake.tokens[slot].flags}, fake.fails["GetTokenInfo"]
}

func (fake *fakeLibrary) OpenSession(slot, _ uint) (pkcs11.SessionHandle, error) {
	return pkcs11.SessionHandle(slot + 1), fake.fails["OpenSession"]
}

func (fake *fakeLibrary) Login(session pkcs11.SessionHandle, user uint, pin string) error {
	fake.of(session).logins = append(fake.of(session).logins, user)
	if pin != rightPIN {
		return pkcs11.Error(pkcs11.CKR_PIN_INCORRECT)
	}
	return fake.fails["Login"]
}

func (fake *fakeLibrary) FindObjectsInit(_ pkcs11.SessionHandle, template []*pkcs11.Attribute) error {
	fake.class = uint(template[0].Value[0])
	return fake.fails["FindObjectsInit"]
}

func (fake *fakeLibrary) FindObjects(
	session pkcs11.SessionHandle, _ int,
) ([]pkcs11.ObjectHandle, bool, error) {
	here := fake.of(session)
	if here.key == nil || (here.publicOnly && fake.class == pkcs11.CKO_PRIVATE_KEY) {
		return nil, false, fake.fails["FindObjects"]
	}
	return []pkcs11.ObjectHandle{pkcs11.ObjectHandle(fake.class)}, false, fake.fails["FindObjects"]
}

func (fake *fakeLibrary) FindObjectsFinal(pkcs11.SessionHandle) error {
	return fake.fails["FindObjectsFinal"]
}

func (fake *fakeLibrary) GetAttributeValue(
	session pkcs11.SessionHandle, _ pkcs11.ObjectHandle, template []*pkcs11.Attribute,
) ([]*pkcs11.Attribute, error) {
	here := fake.of(session)
	value := map[uint][]byte{touchPolicy: here.touch, pkcs11.CKA_ALWAYS_AUTHENTICATE: {0}}
	if here.alwaysAsks {
		value[pkcs11.CKA_ALWAYS_AUTHENTICATE] = []byte{1}
	}
	if here.key != nil {
		curve, _ := asn1.Marshal(here.curve)
		point, _ := here.key.PublicKey.Bytes()
		value[pkcs11.CKA_EC_PARAMS] = curve
		value[pkcs11.CKA_EC_POINT], _ = asn1.Marshal(point)
	}
	found := []*pkcs11.Attribute{}
	for _, asked := range template {
		if value[asked.Type] == nil {
			return nil, pkcs11.Error(pkcs11.CKR_ATTRIBUTE_TYPE_INVALID)
		}
		found = append(found, &pkcs11.Attribute{Type: asked.Type, Value: value[asked.Type]})
	}
	return found, fake.fails["GetAttributeValue"]
}

func (fake *fakeLibrary) SignInit(pkcs11.SessionHandle, []*pkcs11.Mechanism, pkcs11.ObjectHandle) error {
	return fake.fails["SignInit"]
}

func (fake *fakeLibrary) Sign(session pkcs11.SessionHandle, digest []byte) ([]byte, error) {
	fake.of(session).signedTimes++
	return fake.of(session).signs(digest)
}
