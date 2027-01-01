package main

import (
	"crypto/sha256"
	"errors"

	"github.com/miekg/pkcs11"
)

// The touch policy of a private key, as the library of Yubico names it. Other libraries do not know the attribute.
const (
	touchPolicy = pkcs11.CKA_VENDOR_DEFINED + 0x59554200 + 1
	touchAlways = 2
)

// triesLeft refuses before the PIN is asked when a wrong one would lock the key, or it is locked already.
func (device *pivKey) triesLeft(slot uint) error {
	token, err := device.opened.GetTokenInfo(slot)
	if err != nil {
		return err
	}
	switch {
	case token.Flags&pkcs11.CKF_USER_PIN_LOCKED != 0:
		return deviceFailed("The PIN of this hardware key is locked. Unlock it with the tool of its maker.")
	case token.Flags&pkcs11.CKF_USER_PIN_FINAL_TRY != 0:
		return deviceFailed("One PIN try is left, so the PIN was not asked. Give the right PIN once in the tool of " +
			"the key's maker, then try again.")
	default:
		return nil
	}
}

// signWith logs in with the PIN and signs once. A slot that wants the PIN for each signature gets it again.
func (device *pivKey) signWith(key heldKey, pin string, signed []byte) ([]byte, error) {
	if err := device.opened.Login(key.session, pkcs11.CKU_USER, pin); err != nil {
		return nil, err
	}
	object, there, err := device.object(key.session, pkcs11.CKO_PRIVATE_KEY)
	if err != nil {
		return nil, err
	}
	if !there {
		return nil, noKey("The signature slot of this hardware key holds no private key.")
	}
	if policy, known := device.attribute(key.session, object, touchPolicy); known && policy != touchAlways {
		return nil, deviceFailed("This key signs without a touch. Make one that needs a touch for every signature.")
	}
	mechanism := []*pkcs11.Mechanism{pkcs11.NewMechanism(pkcs11.CKM_ECDSA, nil)}
	if err := device.opened.SignInit(key.session, mechanism, object); err != nil {
		return nil, err
	}
	if again, known := device.attribute(key.session, object, pkcs11.CKA_ALWAYS_AUTHENTICATE); known && again != 0 {
		if err := device.opened.Login(key.session, pkcs11.CKU_CONTEXT_SPECIFIC, pin); err != nil {
			return nil, err
		}
	}
	digest := sha256.Sum256(signed)
	return device.opened.Sign(key.session, digest[:])
}

// attribute reads an attribute of one byte, when the library knows it.
func (device *pivKey) attribute(
	session pkcs11.SessionHandle, object pkcs11.ObjectHandle, name uint,
) (byte, bool) {
	found, err := device.opened.GetAttributeValue(session, object, []*pkcs11.Attribute{pkcs11.NewAttribute(name, nil)})
	if err != nil || len(found) != 1 || len(found[0].Value) == 0 {
		return 0, false
	}
	return found[0].Value[0], true
}

func pinError(err error) error {
	var said pkcs11.Error
	if !errors.As(err, &said) {
		return err
	}
	switch said {
	case pkcs11.CKR_PIN_INCORRECT, pkcs11.CKR_PIN_INVALID, pkcs11.CKR_PIN_LEN_RANGE:
		return deviceFailed("That was not the PIN of this hardware key, so nothing was signed.")
	case pkcs11.CKR_PIN_LOCKED:
		return deviceFailed("The PIN of this hardware key is locked. Unlock it with the tool of its maker.")
	default:
		return deviceFailed("The hardware key did not sign. Touch it when it blinks, then try again.")
	}
}
