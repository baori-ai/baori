package passkey

import (
	"bytes"
	"testing"
)

// @obligation UE-24
// TestUE24TheCOSEReaderTakesTheES256Key proves the COSE key reader takes the EC2, P-256, ES256 key and gives the
// bytes after it.
func TestUE24TheCOSEReaderTakesTheES256Key(t *testing.T) {
	a := newAuthenticator(t)
	key, rest, err := coseKey(append(a.coseOf(), 0xff))
	if err != nil || !key.Equal(&a.key.PublicKey) || !bytes.Equal(rest, []byte{0xff}) {
		t.Fatalf("got %v, %v, want the key and the bytes after it", key, err)
	}
}

// @obligation UE-24
// TestUE24TheCOSEReaderTakesOnlyTheES256Shape proves the COSE key reader takes the ES256 key in any label order and
// refuses every other shape.
func TestUE24TheCOSEReaderTakesOnlyTheES256Shape(t *testing.T) {
	a := newAuthenticator(t)
	point, _ := a.key.PublicKey.Bytes()
	pair := func(label int, value []byte) []byte { return append(cborInt(label), value...) }
	x, y := cborBytes(majorBytes, point[1:33]), cborBytes(majorBytes, point[33:])
	build := func(pairs ...[]byte) []byte {
		out := cborHead(majorMap, len(pairs))
		for _, one := range pairs {
			out = append(out, one...)
		}
		return out
	}
	kty, alg, crv := pair(coseKty, cborInt(ktyEC2)), pair(coseAlg, cborInt(algES256)), pair(coseCrv, cborInt(crvP256))
	if _, _, err := coseKey(build(pair(coseY, y), pair(coseX, x), crv, alg, kty)); err != nil {
		t.Fatalf("got %v for another label order, want it read", err)
	}
	offCurve := append([]byte{}, point[33:]...)
	offCurve[31] ^= 1
	bad := map[string][]byte{
		"four pairs":      build(kty, alg, crv, pair(coseX, x)),
		"RSA kty":         build(pair(coseKty, cborInt(3)), alg, crv, pair(coseX, x), pair(coseY, y)),
		"alg -8":          build(kty, pair(coseAlg, cborInt(-8)), crv, pair(coseX, x), pair(coseY, y)),
		"P-384":           build(kty, alg, pair(coseCrv, cborInt(2)), pair(coseX, x), pair(coseY, y)),
		"repeated label":  build(kty, kty, crv, pair(coseX, x), pair(coseY, y)),
		"unknown label":   build(kty, alg, crv, pair(coseX, x), pair(-4, y)),
		"short x":         build(kty, alg, crv, pair(coseX, cborBytes(majorBytes, point[1:20])), pair(coseY, y)),
		"text x":          build(kty, alg, crv, pair(coseX, cborBytes(majorText, point[1:33])), pair(coseY, y)),
		"text alg":        build(kty, pair(coseAlg, cborBytes(majorText, []byte("ES256"))), crv, pair(coseX, x)),
		"off the curve":   build(kty, alg, crv, pair(coseX, x), pair(coseY, cborBytes(majorBytes, offCurve))),
		"text label":      build(kty, alg, crv, pair(coseX, x), append(cborBytes(majorText, []byte("y")), y...)),
		"an array":        {0x80},
		"nothing":         {},
		"indefinite map":  {0xbf},
		"cut long length": {0xb9, 0x01},
	}
	for name, raw := range bad {
		if _, _, err := coseKey(raw); err == nil {
			t.Fatalf("%s: got it read, want it refused", name)
		}
	}
}

// @obligation UE-24
// TestUE24TheCBORHeadsTakeOnlyDefiniteLengths proves the reader takes one, two and four byte arguments and refuses an
// eight byte one, a cut argument and integers past its bound.
func TestUE24TheCBORHeadsTakeOnlyDefiniteLengths(t *testing.T) {
	for _, raw := range [][]byte{{0x18, 0x10}, {0x19, 0x00, 0x10}, {0x1a, 0, 0, 0, 0x10}} {
		if value, err := (&cbor{b: raw}).integer(); err != nil || value != 16 {
			t.Fatalf("got %d, %v for % x, want 16", value, err, raw)
		}
	}
	for _, raw := range [][]byte{{0x1b, 0, 0, 0, 0, 0, 0, 0, 1}, {0x19, 0x01}, {0x19, 0xff, 0xff}, {0x40}} {
		if _, err := (&cbor{b: raw}).integer(); err == nil {
			t.Fatalf("got % x read, want it refused", raw)
		}
	}
	if _, err := (&cbor{b: []byte{0x45, 1}}).str(majorBytes); err == nil {
		t.Fatal("got a string longer than its bytes")
	}
}

// @obligation UE-24
// TestUE24TheAttestationReaderTakesOnlyNone proves the attestation object reader takes fmt "none" with an empty
// attStmt and refuses every other format, statement, field or trailing byte.
func TestUE24TheAttestationReaderTakesOnlyNone(t *testing.T) {
	text := func(s string) []byte { return cborBytes(majorText, []byte(s)) }
	data := cborBytes(majorBytes, []byte("data"))
	build := func(pairs ...[]byte) []byte {
		out := cborHead(majorMap, len(pairs)/2)
		for _, one := range pairs {
			out = append(out, one...)
		}
		return out
	}
	good := build(text("authData"), data, text("attStmt"), cborHead(majorMap, 0), text("fmt"), text("none"))
	if raw, err := attestationNone(good); err != nil || string(raw) != "data" {
		t.Fatalf("got %q, %v, want the authData", raw, err)
	}
	bad := map[string][]byte{
		"packed":     build(text("fmt"), text("packed"), text("attStmt"), cborHead(majorMap, 0), text("authData"), data),
		"statement":  build(text("fmt"), text("none"), text("attStmt"), cborHead(majorMap, 1), text("authData"), data),
		"other":      build(text("fmt"), text("none"), text("x"), cborHead(majorMap, 0), text("authData"), data),
		"repeated":   build(text("fmt"), text("none"), text("fmt"), text("none"), text("authData"), data),
		"no data":    build(text("fmt"), text("none"), text("attStmt"), cborHead(majorMap, 0), text("y"), data),
		"trailing":   append(append([]byte{}, good...), 0),
		"two pairs":  build(text("fmt"), text("none"), text("authData"), data),
		"bytes name": build(cborBytes(majorBytes, []byte("fmt")), text("none"), text("a"), data, text("b"), data),
	}
	for name, raw := range bad {
		if _, err := attestationNone(raw); err == nil {
			t.Fatalf("%s: got it read, want it refused", name)
		}
	}
}

// @obligation UE-24
// TestUE24TheAuthenticatorDataReaderRefusesOtherShapes proves short data, extension data, a key on an assertion, no
// key on a registration, a cut credential id and bytes after the key are refused.
func TestUE24TheAuthenticatorDataReaderRefusesOtherShapes(t *testing.T) {
	a := newAuthenticator(t)
	withKey := a.authData(true)
	if _, err := readAuthData(withKey, true); err != nil {
		t.Fatalf("got %v, want a registration read", err)
	}
	extension := a.authData(false)
	extension[32] |= flagED
	cut := append([]byte{}, withKey[:authDataHead+aaguidLen+1]...)
	cut[32] |= flagAT
	empty := append([]byte{}, withKey[:authDataHead+aaguidLen]...)
	empty = append(empty, 0, 0)
	bad := map[string]struct {
		raw     []byte
		withKey bool
	}{
		"short":          {withKey[:10], false},
		"extension data": {extension, false},
		"key on assert":  {withKey, false},
		"no key":         {a.authData(false), true},
		"trailing":       {append(a.authData(false), 0), false},
		"after the key":  {append(append([]byte{}, withKey...), 0), true},
		"cut length":     {cut, true},
		"empty id":       {empty, true},
		"cut id":         {withKey[:authDataHead+aaguidLen+2+4], true},
	}
	for name, c := range bad {
		if _, err := readAuthData(c.raw, c.withKey); err == nil {
			t.Fatalf("%s: got it read, want it refused", name)
		}
	}
}

// FuzzCOSEKey proves the COSE key reader never panics and that whatever it takes is a P-256 key.
func FuzzCOSEKey(f *testing.F) {
	f.Add((&authenticator{key: mustKey(f), alg: algES256}).coseOf())
	f.Add([]byte{0xa5, 0x01, 0x02})
	f.Fuzz(func(t *testing.T, raw []byte) {
		key, _, err := coseKey(raw)
		if err == nil && key.Curve.Params().Name != "P-256" {
			t.Fatalf("got a key on %s", key.Curve.Params().Name)
		}
	})
}

// FuzzAuthData proves the authenticator data and attestation readers never panic on any bytes.
func FuzzAuthData(f *testing.F) {
	a := &authenticator{
		key: mustKey(f), alg: algES256, id: []byte("id"), rpID: "runtime.example.test",
		flags: flagUP | flagUV,
	}
	f.Add(a.authData(true))
	f.Add(a.authData(false))
	f.Fuzz(func(_ *testing.T, raw []byte) {
		_, _ = readAuthData(raw, true)
		_, _ = readAuthData(raw, false)
		_, _ = attestationNone(raw)
	})
}
