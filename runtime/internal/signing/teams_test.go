package signing_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	botApp     = "00000000-0000-0000-0000-00000000b07a"
	keyID      = "fake-kid"
	serviceURL = "https://smba.trafficmanager.net/emea/"
	authorize  = "Authorization"
)

func teamsKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func keysOf(key *rsa.PrivateKey, endorsements ...string) signing.TeamsKeys {
	return func(kid string) (signing.TeamsKey, error) {
		if kid != keyID {
			return signing.TeamsKey{}, errors.New("no such key")
		}
		return signing.TeamsKey{Public: &key.PublicKey, Endorsements: endorsements}, nil
	}
}

func bearer(t *testing.T, key *rsa.PrivateKey, claims signing.TeamsClaims) http.Header {
	t.Helper()
	token, err := signing.SignTeams(key, keyID, claims)
	if err != nil {
		t.Fatal(err)
	}
	header := http.Header{}
	header.Set(authorize, "Bearer "+token)
	return header
}

func claimsAt(at time.Time) signing.TeamsClaims {
	return signing.TeamsClaims{
		Issuer: signing.TeamsIssuer, Audience: botApp, ServiceURL: serviceURL,
		NotBefore: at.Add(-time.Minute).Unix(), Expires: at.Add(time.Hour).Unix(),
	}
}

func TestAC37ATeamsTokenSignedForThisBotIsTakenWithItsServiceAddress(t *testing.T) {
	key, now := teamsKey(t), time.Unix(1793714400, 0)
	got, err := signing.VerifyTeams(signing.TeamsToken{
		Header: bearer(t, key, claimsAt(now)), AppID: botApp, Now: now, Keys: keysOf(key, "msteams"),
	})
	if err != nil || got.ServiceURL != serviceURL {
		t.Fatalf("claims %+v (%v)", got, err)
	}
	late := now.Add(time.Hour + 4*time.Minute)
	if _, err := signing.VerifyTeams(signing.TeamsToken{
		Header: bearer(t, key, claimsAt(now)), AppID: botApp, Now: late, Keys: keysOf(key, "msteams"),
	}); err != nil {
		t.Fatalf("a token inside the five minute window was refused: %v", err)
	}
}

func TestAC37ABadExpiredForeignOrUnendorsedTeamsTokenIsRefused(t *testing.T) {
	key, other, now := teamsKey(t), teamsKey(t), time.Unix(1793714400, 0)
	good := claimsAt(now)
	wrongIssuer, wrongApp, noService := good, good, good
	wrongIssuer.Issuer, wrongApp.Audience, noService.ServiceURL = "https://sts.example/", "another-bot", ""
	cases := map[string]signing.TeamsToken{
		"expired":     {Header: bearer(t, key, good), Now: now.Add(time.Hour + 6*time.Minute)},
		"early":       {Header: bearer(t, key, good), Now: now.Add(-7 * time.Minute)},
		"issuer":      {Header: bearer(t, key, wrongIssuer), Now: now},
		"audience":    {Header: bearer(t, key, wrongApp), Now: now},
		"service":     {Header: bearer(t, key, noService), Now: now},
		"forged":      {Header: bearer(t, other, good), Now: now},
		"unendorsed":  {Header: bearer(t, key, good), Now: now, Keys: keysOf(key, "webchat")},
		"no bearer":   {Header: http.Header{}, Now: now},
		"tampered":    {Header: tampered(bearer(t, key, good)), Now: now},
		"other alg":   {Header: withHead(bearer(t, key, good), `{"alg":"none","kid":"fake-kid"}`), Now: now},
		"unknown kid": {Header: withHead(bearer(t, key, good), `{"alg":"RS256","kid":"x"}`), Now: now},
		"not base64":  {Header: http.Header{authorize: {"Bearer a.b.!"}}, Now: now},
	}
	for name, token := range cases {
		token.AppID = botApp
		if token.Keys == nil {
			token.Keys = keysOf(key, "msteams")
		}
		if _, err := signing.VerifyTeams(token); !errors.Is(err, signing.ErrRefused) {
			t.Errorf("%s: got %v, want ErrRefused", name, err)
		}
	}
}

func tampered(header http.Header) http.Header {
	parts := strings.Split(header.Get(authorize), ".")
	parts[1] = base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"x"}`))
	return http.Header{authorize: {strings.Join(parts, ".")}}
}

func withHead(header http.Header, head string) http.Header {
	parts := strings.Split(header.Get(authorize), ".")
	parts[0] = "Bearer " + base64.RawURLEncoding.EncodeToString([]byte(head))
	return http.Header{authorize: {strings.Join(parts, ".")}}
}

func TestAC37MicrosoftsPublishedKeysAreReadByIDWithTheirEndorsements(t *testing.T) {
	key := teamsKey(t)
	n := base64.RawURLEncoding.EncodeToString(key.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())
	set := fmt.Sprintf(`{"keys":[{"kty":"RSA","kid":"%s","n":"%s","e":"%s","endorsements":["msteams"]},`+
		`{"kty":"EC","kid":"ec"},{"kty":"RSA","kid":"bad","n":"!","e":"AQAB"}]}`, keyID, n, e)
	keys, err := signing.ParseTeamsKeys([]byte(set))
	same := len(keys) == 1 && key.PublicKey.Equal(keys[keyID].Public)
	if err != nil || !same || keys[keyID].Endorsements[0] != "msteams" {
		t.Fatalf("keys %+v (%v)", keys, err)
	}
	if _, err := signing.ParseTeamsKeys([]byte("not json")); !errors.Is(err, signing.ErrRefused) {
		t.Fatalf("a broken key set: %v", err)
	}
}

func TestAC42ATeamsAnswerIsTakenOnlyWhenItsReplyAddressIsTheTokens(t *testing.T) {
	key, now := teamsKey(t), time.Unix(1793714400, 0)
	header := bearer(t, key, claimsAt(now))
	request := func(body string) signing.Request {
		return signing.Request{
			Scheme: signing.SchemeTeams, Secret: botApp, Header: header, Body: []byte(body), Now: now,
			Keys: keysOf(key, "msteams"),
		}
	}
	if err := signing.Verify(request(`{"serviceUrl":"https://SMBA.trafficmanager.net/emea"}`)); err != nil {
		t.Fatalf("got %v, want the token's own address taken", err)
	}
	for name, body := range map[string]string{
		"another address": `{"serviceUrl":"https://evil.example/emea/"}`, "no address": `{}`, "not json": `x`,
	} {
		if err := signing.Verify(request(body)); !errors.Is(err, signing.ErrRefused) {
			t.Errorf("%s: got %v, want refused", name, err)
		}
	}
	forged := request(`{"serviceUrl":"` + serviceURL + `"}`)
	forged.Keys = keysOf(teamsKey(t), "msteams")
	if err := signing.Verify(forged); !errors.Is(err, signing.ErrRefused) {
		t.Errorf("got %v, want a token under another key refused", err)
	}
}
