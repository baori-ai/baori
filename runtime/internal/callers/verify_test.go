package callers_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	appIssuer = "https://login.shop.example"
	appAud    = "baori-shop"
	resource  = "https://guard.shop.example"
	kid       = "app-1"
)

const (
	consoleClient = "console-client"
	personClaim   = "sub"
	kindClient    = "client"
	kindUser      = "user"
	supportEntry  = "support"
	partnerURL    = "https://partner.example"
	saraName      = "shop#00u-sara"
	nonceOne      = "n-1"
)

var at = time.Unix(1_800_000_000, 0) //nolint:gochecknoglobals // one fixed instant every case reads

type fixture struct {
	key      *ecdsa.PrivateKey
	verifier *callers.Verifier
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	lookup := func(id string) (signing.JWK, error) {
		if id != kid {
			return signing.JWK{}, signing.ErrNoKey
		}
		return signing.JWK{Public: key.Public()}, nil
	}
	return fixture{key: key, verifier: &callers.Verifier{
		Issuers: []callers.Issuer{
			{
				Name: issuerShop, URL: appIssuer, Audience: appAud, Person: personClaim, Kinds: []string{kindUser, kindClient},
				Entries: []string{supportEntry},
			},
			{Name: "partner", URL: partnerURL, Audience: appAud, Person: personClaim, Kinds: []string{kindUser}},
		},
		Keys:     func(string) signing.KeyLookup { return lookup },
		Resource: resource,
	}}
}

func (f fixture) token(t *testing.T, change func(map[string]any)) string {
	t.Helper()
	claims := map[string]any{
		"iss": appIssuer, "aud": appAud, "sub": "00u-sara", "exp": at.Unix(), "nbf": at.Unix(),
		"auth_time": at.Add(-time.Minute).Unix(), "email": "team@shop.example",
	}
	if change != nil {
		change(claims)
	}
	token, err := signing.SignJWT(f.key, kid, claims)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func (f fixture) user(token string, now time.Time) (callers.Person, error) {
	return f.verifier.Verify(callers.Presented{Token: token, Kind: kindUser, Entry: supportEntry, Now: now})
}

func TestAC19UserTokenWrongSignatureAudienceExpiryRefused(t *testing.T) {
	f := newFixture(t)
	other := newFixture(t)
	refused := map[string]string{
		"wrong signature": other.token(t, nil),
		"wrong audience":  f.token(t, func(c map[string]any) { c["aud"] = "another-app" }),
		"wrong issuer":    f.token(t, func(c map[string]any) { c["iss"] = partnerURL }),
		"no person":       f.token(t, func(c map[string]any) { delete(c, "sub") }),
		"no expiry":       f.token(t, func(c map[string]any) { delete(c, "exp") }),
		"unlisted issuer": f.token(t, func(c map[string]any) { c["iss"] = "https://elsewhere.example" }),
	}
	for name, token := range refused {
		if _, err := f.user(token, at); !errors.Is(err, callers.ErrRefused) {
			t.Errorf("%s: got %v, want refused", name, err)
		}
	}
	good := f.token(t, nil)
	limits := map[string]struct {
		now  time.Time
		pass bool
	}{
		"expired at the limit":             {at.Add(signing.Tolerance), true},
		"expired one second before limit":  {at.Add(signing.Tolerance - time.Second), true},
		"expired one second after limit":   {at.Add(signing.Tolerance + time.Second), false},
		"future nbf at the limit":          {at.Add(-signing.Tolerance), true},
		"future nbf one second after":      {at.Add(-signing.Tolerance + time.Second), true},
		"future nbf one second before it":  {at.Add(-signing.Tolerance - time.Second), false},
		"inside the window, the plain way": {at, true},
	}
	for name, c := range limits {
		if _, err := f.user(good, c.now); (err == nil) != c.pass {
			t.Errorf("%s: got %v, want passing %v", name, err, c.pass)
		}
	}
}

func TestAC23AVerifiedPersonIsIssuerAndSubjectNeverTheEmail(t *testing.T) {
	f := newFixture(t)
	person, err := f.user(f.token(t, nil), at)
	if err != nil {
		t.Fatal(err)
	}
	actor := person.Actor()
	want := events.Actor{Kind: events.ActorUser, Name: saraName}
	if actor != want || !person.AuthTime.Equal(at.Add(-time.Minute)) || strings.Contains(actor.Name, "@") {
		t.Errorf("got %+v at %v, want %+v with its auth time", actor, person.AuthTime, want)
	}
	if actor.Subject() != "user:shop#00u-sara" || actor.Person() != saraName {
		t.Errorf("subject %q person %q", actor.Subject(), actor.Person())
	}
}

func TestAC21AnIssuerListedForOneEntryIsRefusedAtAnother(t *testing.T) {
	f := newFixture(t)
	token := f.token(t, nil)
	billing := callers.Presented{Token: token, Kind: kindUser, Entry: "billing", Now: at}
	if _, err := f.verifier.Verify(billing); err == nil {
		t.Error("an issuer listed for support was taken at billing")
	}
	partner := f.token(t, func(c map[string]any) { c["iss"] = partnerURL })
	if _, err := f.user(partner, at); err == nil {
		t.Error("an issuer listing no entry was taken")
	}
}

func TestAC24ClientTokenWrongAudienceRefused(t *testing.T) {
	f := newFixture(t)
	client := func(change func(map[string]any)) (callers.Person, error) {
		token := f.token(t, func(c map[string]any) {
			c["aud"], c["client_id"] = []string{resource}, "desk-app"
			if change != nil {
				change(c)
			}
		})
		return f.verifier.Verify(callers.Presented{Token: token, Kind: kindClient, Entry: supportEntry, Now: at})
	}
	refused := map[string]func(map[string]any){
		"another resource": func(c map[string]any) { c["aud"] = appAud },
		"expired":          func(c map[string]any) { c["exp"] = at.Add(-time.Hour).Unix() },
		"no person":        func(c map[string]any) { delete(c, "sub") },
		"no client":        func(c map[string]any) { delete(c, "client_id") },
	}
	for name, change := range refused {
		if _, err := client(change); err == nil {
			t.Errorf("%s: a client token was taken", name)
		}
	}
	person, err := client(nil)
	if err != nil || person.Actor() != (events.Actor{Kind: kindClient, Name: saraName, Client: "desk-app"}) {
		t.Fatalf("got %+v %v", person, err)
	}
	azp, err := client(func(c map[string]any) { delete(c, "client_id"); c["azp"] = "via-azp" })
	if err != nil || azp.Client != "via-azp" || azp.Actor().Subject() != "user:shop#00u-sara" {
		t.Errorf("got %+v %v, want the client from azp", azp, err)
	}
}

func TestAC24TheResourceMetadataNamesTheClientIssuersAndARefusalPointsAtIt(t *testing.T) {
	f := newFixture(t)
	meta := f.verifier.Metadata()
	servers, _ := meta["authorization_servers"].([]string)
	if meta["resource"] != resource || len(servers) != 1 || servers[0] != appIssuer {
		t.Errorf("got %v", meta)
	}
	want := `Bearer resource_metadata="` + resource + callers.MetadataPath + `"`
	if f.verifier.Challenge("client") != want || f.verifier.Challenge("user") != "Bearer" {
		t.Errorf("got %q and %q", f.verifier.Challenge("client"), f.verifier.Challenge("user"))
	}
	if (&callers.Verifier{}).Challenge("client") != "Bearer" {
		t.Error("a guard with no resource address pointed at metadata")
	}
}

func TestAC26TheConsoleIDTokenNeedsTheNonceAndTheClientAsAudience(t *testing.T) {
	f := newFixture(t)
	console := callers.Console{
		Issuer: f.verifier.Issuers[0], ClientID: consoleClient, Environment: envProd, Company: companyAcme,
	}
	token := f.token(t, func(c map[string]any) {
		c["aud"], c["nonce"], c["environment"], c["company"] = consoleClient, nonceOne, envProd, companyAcme
	})
	if _, err := f.verifier.VerifyID(token, console, callers.IDCheck{Nonce: nonceOne, Now: at}); err != nil {
		t.Fatalf("a good ID token: %v", err)
	}
	for name, nonce := range map[string]string{"another nonce": "n-2", "no nonce": ""} {
		if _, err := f.verifier.VerifyID(token, console, callers.IDCheck{Nonce: nonce, Now: at}); err == nil {
			t.Errorf("%s: the ID token was taken", name)
		}
	}
	none := &callers.Verifier{Issuers: f.verifier.Issuers}
	if _, err := none.VerifyID(token, console, callers.IDCheck{Nonce: nonceOne, Now: at}); err == nil {
		t.Error("a verifier with no keys took a token")
	}
}
