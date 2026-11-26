package passkey

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/binary"
)

// The one COSE key shape a server passkey may have (RFC 9053): an EC2 key (kty 2) for ES256 (alg -7) on P-256
// (crv 1), with its 32-byte x and y coordinates.
const (
	coseKty       = 1
	coseAlg       = 3
	coseCrv       = -1
	coseX         = -2
	coseY         = -3
	ktyEC2        = 2
	algES256      = -7
	crvP256       = 1
	coordinateLen = 32
)

// coseKey reads a COSE key of exactly the EC2, P-256, ES256 shape from the front of raw and gives the key with the
// bytes after it. Any other key type, algorithm, curve, extra or repeated label, or a point off the curve, is refused.
func coseKey(raw []byte) (*ecdsa.PublicKey, []byte, error) {
	c := &cbor{b: raw}
	pairs, err := c.mapOf()
	if err != nil || pairs != 5 {
		return nil, nil, errShape
	}
	seen := map[int]bool{}
	var x, y []byte
	for range pairs {
		label, err := c.integer()
		if err != nil || seen[label] {
			return nil, nil, errShape
		}
		seen[label] = true
		if x, y, err = coseValue(c, label, x, y); err != nil {
			return nil, nil, err
		}
	}
	if len(x) != coordinateLen || len(y) != coordinateLen {
		return nil, nil, errShape
	}
	point := append(append([]byte{4}, x...), y...)
	key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), point)
	if err != nil {
		return nil, nil, errShape
	}
	return key, c.b, nil
}

// coseValue reads the value of one label of the COSE key, refusing any value but the fixed ones.
func coseValue(c *cbor, label int, x, y []byte) ([]byte, []byte, error) {
	fixed := map[int]int{coseKty: ktyEC2, coseAlg: algES256, coseCrv: crvP256}
	if want, ok := fixed[label]; ok {
		value, err := c.integer()
		if err != nil || value != want {
			return nil, nil, errShape
		}
		return x, y, nil
	}
	value, err := c.str(majorBytes)
	switch {
	case err != nil:
		return nil, nil, errShape
	case label == coseX:
		return value, y, nil
	case label == coseY:
		return x, value, nil
	default:
		return nil, nil, errShape
	}
}

// The flags of authenticatorData (WebAuthn 6.1): user present, user verified, attested credential data included and
// extension data included.
const (
	flagUP = 0x01
	flagUV = 0x04
	flagAT = 0x40
	flagED = 0x80
)

// authDataHead is the length of rpIdHash, flags and signCount; aaguidLen the length of the AAGUID that starts the
// attested credential data.
const (
	authDataHead = 37
	aaguidLen    = 16
)

// authData is a read authenticatorData: its rpIdHash, flags and sign counter, and on a registration the credential id
// and its key.
type authData struct {
	rpIDHash     [sha256.Size]byte
	flags        byte
	counter      uint32
	credentialID []byte
	key          *ecdsa.PublicKey
}

// readAuthData reads authenticatorData. A registration (withKey) must carry attested credential data with an ES256
// key and nothing after it; an assertion must carry neither. Extension data is refused on both.
func readAuthData(raw []byte, withKey bool) (authData, error) {
	if len(raw) < authDataHead {
		return authData{}, errShape
	}
	var out authData
	copy(out.rpIDHash[:], raw[:sha256.Size])
	out.flags = raw[32]
	out.counter = binary.BigEndian.Uint32(raw[33:authDataHead])
	rest := raw[authDataHead:]
	if out.flags&flagED != 0 || (out.flags&flagAT != 0) != withKey {
		return authData{}, errShape
	}
	if !withKey {
		if len(rest) != 0 {
			return authData{}, errShape
		}
		return out, nil
	}
	if err := attested(rest, &out); err != nil {
		return authData{}, err
	}
	return out, nil
}

// attested reads the attested credential data that ends a registration's authenticatorData: the AAGUID, the
// credential id and its ES256 key, with nothing after it.
func attested(rest []byte, out *authData) error {
	if len(rest) < aaguidLen+2 {
		return errShape
	}
	length := int(binary.BigEndian.Uint16(rest[aaguidLen:]))
	rest = rest[aaguidLen+2:]
	if length == 0 || length > maxCredentialID || len(rest) < length {
		return errShape
	}
	out.credentialID = rest[:length]
	key, after, err := coseKey(rest[length:])
	if err != nil || len(after) != 0 {
		return errShape
	}
	out.key = key
	return nil
}

// maxCredentialID is the longest credential id WebAuthn allows.
const maxCredentialID = 1023

// attestationNone reads an attestation object with attestation "none": a map of exactly fmt "none", an empty attStmt
// and authData, in any order. It gives the authData bytes.
func attestationNone(raw []byte) ([]byte, error) {
	c := &cbor{b: raw}
	pairs, err := c.mapOf()
	if err != nil || pairs != 3 {
		return nil, errShape
	}
	seen := map[string]bool{}
	var data []byte
	for range pairs {
		name, err := c.str(majorText)
		if err != nil || seen[string(name)] {
			return nil, errShape
		}
		seen[string(name)] = true
		if data, err = attestationValue(c, string(name), data); err != nil {
			return nil, err
		}
	}
	if len(c.b) != 0 || data == nil {
		return nil, errShape
	}
	return data, nil
}

func attestationValue(c *cbor, name string, data []byte) ([]byte, error) {
	switch name {
	case "fmt":
		format, err := c.str(majorText)
		if err != nil || string(format) != "none" {
			return nil, errShape
		}
		return data, nil
	case "attStmt":
		pairs, err := c.mapOf()
		if err != nil || pairs != 0 {
			return nil, errShape
		}
		return data, nil
	case "authData":
		return c.str(majorBytes)
	default:
		return nil, errShape
	}
}
