package signing

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"slices"
	"strings"
	"time"
)

// The only signing algorithms a token may name. Anything else, none and every HS* included, is refused.
const (
	AlgRS256 = "RS256"
	AlgES256 = "ES256"
)

// es256Size is the length of an ES256 signature: r and s, 32 bytes each.
const es256Size = 64

// forbiddenHeaders are header fields that would let a token name its own key or extend the check: a key address, a
// certificate address, an embedded key or chain, and critical extensions. A token carrying any of them is refused.
func forbiddenHeaders() []string {
	return []string{"jku", "x5u", "jwk", "x5c", "crit"}
}

// JWK is one published key, RSA or ECDSA P-256, and the channels it may sign for, which only Teams names.
type JWK struct {
	Public       crypto.PublicKey
	Endorsements []string
}

// KeyLookup gives the published key of a key id, from the one key set the issuer is configured with.
type KeyLookup func(kid string) (JWK, error)

// TokenHead is the header of a token as it is checked: the algorithm and the key id.
type TokenHead struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

// Window is a token's time window: its expiry and its not-before, in seconds since the epoch.
type Window struct {
	Expires   int64 `json:"exp"`
	NotBefore int64 `json:"nbf"`
}

// Within says whether now falls inside the window give or take Tolerance. A window with no expiry is never within.
func (w Window) Within(now time.Time) bool {
	slack := int64(Tolerance / time.Second)
	return w.Expires != 0 && now.Unix() <= w.Expires+slack && now.Unix() >= w.NotBefore-slack
}

// VerifyJWT checks a compact token's form, its header, its algorithm and its signature under the key its kid names in
// the given key set alone, and gives the payload and the key. It reads no time and no claim: the caller checks those.
// Any failure is ErrRefused, and the token is never part of an error.
func VerifyJWT(token string, keys KeyLookup) ([]byte, JWK, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || keys == nil {
		return nil, JWK{}, ErrRefused
	}
	head, ok := readHead(parts[0])
	payload, payloadErr := base64.RawURLEncoding.DecodeString(parts[1])
	signature, signatureErr := base64.RawURLEncoding.DecodeString(parts[2])
	if !ok || payloadErr != nil || signatureErr != nil {
		return nil, JWK{}, ErrRefused
	}
	key, err := keys(head.Kid)
	if err != nil || !signedBy(head.Alg, key.Public, parts[0]+"."+parts[1], signature) {
		return nil, JWK{}, ErrRefused
	}
	return payload, key, nil
}

// PeekIssuer reads the iss claim of a token before it is verified, only to choose which configured issuer's keys check
// it. Nothing else of an unverified token is ever read.
func PeekIssuer(token string) string {
	parts := strings.Split(token, ".")
	var claims struct {
		Issuer string `json:"iss"`
	}
	if len(parts) != 3 || decodePart(parts[1], &claims) != nil {
		return ""
	}
	return claims.Issuer
}

func readHead(part string) (TokenHead, bool) {
	var fields map[string]json.RawMessage
	var head TokenHead
	if decodePart(part, &fields) != nil || decodePart(part, &head) != nil {
		return head, false
	}
	for _, name := range forbiddenHeaders() {
		if _, found := fields[name]; found {
			return head, false
		}
	}
	return head, slices.Contains([]string{AlgRS256, AlgES256}, head.Alg)
}

func signedBy(alg string, public crypto.PublicKey, signed string, signature []byte) bool {
	digest := sha256.Sum256([]byte(signed))
	switch key := public.(type) {
	case *rsa.PublicKey:
		return alg == AlgRS256 && rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature) == nil
	case *ecdsa.PublicKey:
		if alg != AlgES256 || key.Curve != elliptic.P256() || len(signature) != es256Size {
			return false
		}
		r, s := new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])
		return ecdsa.Verify(key, digest[:], r, s)
	}
	return false
}

func decodePart(part string, into any) error {
	data, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

// SignJWT makes a token under an RSA key with RS256 or an ECDSA P-256 key with ES256, so fakes and tests play tokens
// offline under keys made for the process.
func SignJWT(key crypto.Signer, kid string, claims any) (string, error) {
	alg := AlgRS256
	if _, ec := key.(*ecdsa.PrivateKey); ec {
		alg = AlgES256
	}
	head, _ := json.Marshal(TokenHead{Alg: alg, Kid: kid})
	body, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signed := base64.RawURLEncoding.EncodeToString(head) + "." + base64.RawURLEncoding.EncodeToString(body)
	digest := sha256.Sum256([]byte(signed))
	signature, err := signDigest(key, digest[:])
	if err != nil {
		return "", err
	}
	return signed + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

func signDigest(key crypto.Signer, digest []byte) ([]byte, error) {
	ec, isEC := key.(*ecdsa.PrivateKey)
	if !isEC {
		return key.Sign(nil, digest, crypto.SHA256)
	}
	r, s, err := ecdsa.Sign(rand.Reader, ec, digest)
	if err != nil {
		return nil, err
	}
	out := make([]byte, es256Size)
	r.FillBytes(out[:32])
	s.FillBytes(out[32:])
	return out, nil
}
