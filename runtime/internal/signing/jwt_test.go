package signing_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	jwtKid   = "app-key"
	algField = "alg"
	kidField = "kid"
)

func ecKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func lookupOf(public crypto.PublicKey) signing.KeyLookup {
	return func(kid string) (signing.JWK, error) {
		if kid != jwtKid {
			return signing.JWK{}, signing.ErrNoKey
		}
		return signing.JWK{Public: public}, nil
	}
}

func minted(t *testing.T, key crypto.Signer, claims any) string {
	t.Helper()
	token, err := signing.SignJWT(key, jwtKid, claims)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func headed(token string, head map[string]any) string {
	data, _ := json.Marshal(head)
	parts := strings.Split(token, ".")
	parts[0] = base64.RawURLEncoding.EncodeToString(data)
	return strings.Join(parts, ".")
}

func TestAC19BothAllowedAlgorithmsVerifyUnderTheirOwnKeyAndAWrongSignatureIsRefused(t *testing.T) {
	rsaKey, ec := teamsKey(t), ecKey(t)
	claims := map[string]any{"iss": "https://id.example", "sub": "p-1"}
	for name, signer := range map[string]crypto.Signer{signing.AlgRS256: rsaKey, signing.AlgES256: ec} {
		token := minted(t, signer, claims)
		payload, _, err := signing.VerifyJWT(token, lookupOf(signer.Public()))
		if err != nil || !strings.Contains(string(payload), "p-1") {
			t.Errorf("%s: got %s %v, want the payload", name, payload, err)
		}
		if signing.PeekIssuer(token) != "https://id.example" {
			t.Errorf("%s: the issuer was not read", name)
		}
	}
	other := ecKey(t)
	forged := minted(t, other, claims)
	if _, _, err := signing.VerifyJWT(forged, lookupOf(ec.Public())); !errors.Is(err, signing.ErrRefused) {
		t.Errorf("a wrong signature: got %v, want refused", err)
	}
	crossed := headed(minted(t, ec, claims), map[string]any{algField: "RS256", kidField: jwtKid})
	if _, _, err := signing.VerifyJWT(crossed, lookupOf(ec.Public())); err == nil {
		t.Error("an ES256 key took a token naming RS256")
	}
}

func TestAC20TokensNamingTheirOwnKeyOrAForbiddenAlgorithmAreRefused(t *testing.T) {
	key := ecKey(t)
	good := minted(t, key, map[string]any{"sub": "p-1"})
	heads := map[string]map[string]any{
		"jku":          {algField: signing.AlgES256, kidField: jwtKid, "jku": "https://evil.example/keys"},
		"x5u":          {algField: signing.AlgES256, kidField: jwtKid, "x5u": "https://evil.example/cert"},
		"embedded jwk": {algField: signing.AlgES256, kidField: jwtKid, "jwk": map[string]string{"kty": "EC"}},
		"x5c":          {algField: signing.AlgES256, kidField: jwtKid, "x5c": []string{"MIIB"}},
		"crit":         {algField: signing.AlgES256, kidField: jwtKid, "crit": []string{"exp"}},
		"alg none":     {algField: "none", kidField: jwtKid},
		"HS256 named":  {algField: "HS256", kidField: jwtKid},
		"no alg":       {kidField: jwtKid},
	}
	for name, head := range heads {
		if _, _, err := signing.VerifyJWT(headed(good, head), lookupOf(key.Public())); !errors.Is(err, signing.ErrRefused) {
			t.Errorf("%s: got %v, want refused", name, err)
		}
	}
	unsigned := strings.Join(strings.Split(headed(good, heads["alg none"]), ".")[:2], ".") + "."
	if _, _, err := signing.VerifyJWT(unsigned, lookupOf(key.Public())); err == nil {
		t.Error("an unsigned token was taken")
	}
	for _, broken := range []string{"", "a.b", "!.e30.AA", "e30.!.AA", "e30.e30.!", good + ".x"} {
		if _, _, err := signing.VerifyJWT(broken, lookupOf(key.Public())); err == nil {
			t.Errorf("%q was taken", broken)
		}
	}
	if _, _, err := signing.VerifyJWT(good, nil); err == nil || signing.PeekIssuer("a.!.c") != "" {
		t.Error("a token was taken with no key set, or an unreadable issuer was read")
	}
}

func TestAC19AWindowHoldsAtEachLimitAndRefusesOneSecondPast(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	window := signing.Window{Expires: at.Unix(), NotBefore: at.Unix()}
	cases := map[string]struct {
		now  time.Time
		want bool
	}{
		"at the expiry limit":             {at.Add(signing.Tolerance), true},
		"one second before expiry limit":  {at.Add(signing.Tolerance - time.Second), true},
		"one second after expiry limit":   {at.Add(signing.Tolerance + time.Second), false},
		"at the not-before limit":         {at.Add(-signing.Tolerance), true},
		"one second after not-before":     {at.Add(-signing.Tolerance + time.Second), true},
		"one second before not-before":    {at.Add(-signing.Tolerance - time.Second), false},
		"no expiry is never within reach": {at, false},
	}
	for name, c := range cases {
		checked := window
		if name == "no expiry is never within reach" {
			checked.Expires = 0
		}
		if got := checked.Within(c.now); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}

func TestAC22APublishedSetReadsRSAAndP256KeysAndLeavesOthersOut(t *testing.T) {
	key := ecKey(t)
	x := base64.RawURLEncoding.EncodeToString(key.X.FillBytes(make([]byte, 32)))
	y := base64.RawURLEncoding.EncodeToString(key.Y.FillBytes(make([]byte, 32)))
	set := `{"keys":[{"kty":"EC","crv":"P-256","kid":"ec","x":"` + x + `","y":"` + y + `"},` +
		`{"kty":"EC","crv":"P-384","kid":"p384","x":"` + x + `","y":"` + y + `"},` +
		`{"kty":"EC","crv":"P-256","kid":"off","x":"` + y + `","y":"` + y + `"},` +
		`{"kty":"oct","kid":"secret","k":"c2VjcmV0"}]}`
	keys, err := signing.ParseKeys([]byte(set))
	if err != nil || len(keys) != 1 || !key.PublicKey.Equal(keys["ec"].Public) {
		t.Fatalf("got %v %v, want the one P-256 key", keys, err)
	}
}
