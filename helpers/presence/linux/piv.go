package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"math/big"

	"github.com/miekg/pkcs11"
)

// library is the part of PKCS#11 this helper uses.
type library interface {
	Initialize(options ...pkcs11.InitializeOption) error
	Finalize() error
	GetSlotList(tokenPresent bool) ([]uint, error)
	GetSlotInfo(slot uint) (pkcs11.SlotInfo, error)
	GetTokenInfo(slot uint) (pkcs11.TokenInfo, error)
	OpenSession(slot, flags uint) (pkcs11.SessionHandle, error)
	Login(session pkcs11.SessionHandle, user uint, pin string) error
	FindObjectsInit(session pkcs11.SessionHandle, template []*pkcs11.Attribute) error
	FindObjects(session pkcs11.SessionHandle, most int) ([]pkcs11.ObjectHandle, bool, error)
	FindObjectsFinal(session pkcs11.SessionHandle) error
	GetAttributeValue(
		session pkcs11.SessionHandle, object pkcs11.ObjectHandle, template []*pkcs11.Attribute,
	) ([]*pkcs11.Attribute, error)
	SignInit(session pkcs11.SessionHandle, mechanism []*pkcs11.Mechanism, key pkcs11.ObjectHandle) error
	Sign(session pkcs11.SessionHandle, message []byte) ([]byte, error)
}

// pivKey is a hardware key with a PIV signature slot.
type pivKey struct {
	load      func() (library, error)
	window    pinWindow
	keyStore  string
	fidoOnly  func() bool
	acceptsHW func(flags uint) bool
	opened    library
}

// heldKey is the public half of a key, as SubjectPublicKeyInfo, and where it was found.
type heldKey struct {
	id      string
	spki    []byte
	public  *ecdsa.PublicKey
	slot    uint
	session pkcs11.SessionHandle
}

// signatureSlot is the CKA_ID both OpenSC and the library of Yubico give PIV slot 9c, the one for signatures.
const signatureSlot = 2

func (device *pivKey) store() string { return device.keyStore }

func (device *pivKey) held(wanted string) (heldKey, error) {
	if err := device.open(); err != nil {
		return heldKey{}, err
	}
	slots, err := device.tokens()
	if err != nil {
		return heldKey{}, err
	}
	found := []heldKey{}
	for _, slot := range slots {
		key, there, err := device.keyIn(slot)
		if err != nil {
			return heldKey{}, err
		}
		if there && (wanted == "" || wanted == key.id) {
			found = append(found, key)
		}
	}
	switch {
	case len(found) == 1:
		return found[0], nil
	case len(found) > 1:
		return heldKey{}, deviceFailed("More than one hardware key is connected. Leave one, then try again.")
	default:
		return heldKey{}, noKey("The signature slot of this hardware key does not hold that P-256 key.")
	}
}

func (device *pivKey) open() error {
	opened, err := device.load()
	if err != nil {
		return err
	}
	if err := opened.Initialize(); err != nil {
		return err
	}
	device.opened = opened
	return nil
}

// tokens lists the slots with a hardware key that was set up.
func (device *pivKey) tokens() ([]uint, error) {
	slots, err := device.opened.GetSlotList(true)
	if err != nil {
		return nil, err
	}
	ready := []uint{}
	for _, slot := range slots {
		about, err := device.opened.GetSlotInfo(slot)
		if err != nil {
			return nil, err
		}
		token, err := device.opened.GetTokenInfo(slot)
		if err != nil {
			return nil, err
		}
		if device.acceptsHW(about.Flags) && token.Flags&pkcs11.CKF_TOKEN_INITIALIZED != 0 {
			ready = append(ready, slot)
		}
	}
	if len(ready) > 0 {
		return ready, nil
	}
	if device.fidoOnly() {
		return nil, deviceFailed("This security key offers FIDO2 only, and Baori needs one with PIV.")
	}
	return nil, deviceFailed("No hardware key with PIV is connected. Connect it, then try again.")
}

func (device *pivKey) keyIn(slot uint) (heldKey, bool, error) {
	session, err := device.opened.OpenSession(slot, pkcs11.CKF_SERIAL_SESSION)
	if err != nil {
		return heldKey{}, false, err
	}
	object, there, err := device.object(session, pkcs11.CKO_PUBLIC_KEY)
	if err != nil || !there {
		return heldKey{}, false, err
	}
	point, err := device.opened.GetAttributeValue(session, object, []*pkcs11.Attribute{
		pkcs11.NewAttribute(pkcs11.CKA_EC_PARAMS, nil), pkcs11.NewAttribute(pkcs11.CKA_EC_POINT, nil),
	})
	if err != nil || len(point) != 2 {
		return heldKey{}, false, err
	}
	public, ok := p256(point[0].Value, point[1].Value)
	if !ok {
		return heldKey{}, false, nil
	}
	spki, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		return heldKey{}, false, err
	}
	digest := sha256.Sum256(spki)
	id := "sha256:" + hex.EncodeToString(digest[:])
	return heldKey{id: id, spki: spki, public: public, slot: slot, session: session}, true, nil
}

// object finds the elliptic curve key of one class in the signature slot.
func (device *pivKey) object(session pkcs11.SessionHandle, class uint) (pkcs11.ObjectHandle, bool, error) {
	template := []*pkcs11.Attribute{
		pkcs11.NewAttribute(pkcs11.CKA_CLASS, class),
		pkcs11.NewAttribute(pkcs11.CKA_KEY_TYPE, pkcs11.CKK_EC),
		pkcs11.NewAttribute(pkcs11.CKA_ID, []byte{signatureSlot}),
	}
	if err := device.opened.FindObjectsInit(session, template); err != nil {
		return 0, false, err
	}
	objects, _, err := device.opened.FindObjects(session, 1)
	if err != nil {
		return 0, false, err
	}
	if err := device.opened.FindObjectsFinal(session); err != nil {
		return 0, false, err
	}
	if len(objects) == 0 {
		return 0, false, nil
	}
	return objects[0], true, nil
}

// p256 reads the public key of a P-256 object. The point is an octet string, which some libraries leave out.
func p256(params, point []byte) (*ecdsa.PublicKey, bool) {
	var curve asn1.ObjectIdentifier
	rest, err := asn1.Unmarshal(params, &curve)
	if err != nil || len(rest) > 0 || !curve.Equal(asn1.ObjectIdentifier{1, 2, 840, 10045, 3, 1, 7}) {
		return nil, false
	}
	var inner []byte
	if rest, err := asn1.Unmarshal(point, &inner); err == nil && len(rest) == 0 {
		point = inner
	}
	public, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), point)
	return public, err == nil
}

// derOf writes a raw signature, r then s of 32 bytes each, as the ASN.1 every verifier of Baori reads.
func derOf(raw []byte) ([]byte, error) {
	if len(raw) != 64 {
		return nil, deviceFailed("The hardware key gave a signature that cannot be read.")
	}
	return asn1.Marshal(struct{ R, S *big.Int }{
		new(big.Int).SetBytes(raw[:32]), new(big.Int).SetBytes(raw[32:]),
	})
}

func (device *pivKey) sign(ctx context.Context, key heldKey, signed []byte, reason string) ([]byte, error) {
	if err := device.window.ready(); err != nil {
		return nil, err
	}
	if err := device.triesLeft(key.slot); err != nil {
		return nil, err
	}
	pin, err := device.window.ask(ctx, reason)
	if err != nil {
		return nil, err
	}
	raw, err := device.signWith(key, pin, signed)
	if err != nil {
		return nil, pinError(err)
	}
	signature, err := derOf(raw)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(signed)
	if !ecdsa.VerifyASN1(key.public, digest[:], signature) {
		return nil, deviceFailed("The hardware key signed with another key than its signature slot shows.")
	}
	return signature, nil
}
