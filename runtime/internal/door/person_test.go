package door_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	appIssuer     = "https://login.shop.example"
	refundAgent   = "refund"
	supportGroup  = "support"
	callerAddress = "203.0.113.9"
)

func personRoute(kind string) entries.Route {
	return entries.Route{
		Kind: entries.KindHTTP, Address: "/support/refunds", Agent: refundAgent, Group: supportGroup,
		Auth: entries.Auth{Kind: kind},
	}
}

func personDoor(t *testing.T) (*door.Door, func(audience string) string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	verifier := &callers.Verifier{
		Issuers: []callers.Issuer{{
			Name: "shop", URL: appIssuer, Audience: "app", Person: "sub", Kinds: []string{"user", "client"},
			Entries: []string{supportGroup},
		}},
		Keys: func(string) signing.KeyLookup {
			return func(string) (signing.JWK, error) { return signing.JWK{Public: key.Public()}, nil }
		},
		Resource: "https://guard.example",
	}
	mint := func(audience string) string {
		token, _ := signing.SignJWT(key, "k", map[string]any{
			"iss": appIssuer, "aud": audience, "sub": "00u-sara", "client_id": "desk-app",
			"exp": moment().Add(time.Hour).Unix(),
		})
		return token
	}
	return &door.Door{Limiter: door.NewLimiter(), Callers: verifier}, mint
}

func ownKindOnly(t *testing.T, verdict door.Verdict) {
	t.Helper()
	if !verdict.MayRun(personRoute("user")) || verdict.MayRun(personRoute("client")) {
		t.Error("a person may run only routes of its own kind")
	}
}

func TestAC19AUserRouteAdmitsOnlyAVerifiedPersonAsItself(t *testing.T) {
	d, mint := personDoor(t)
	call := door.Call{Bearer: mint("app"), Now: moment(), Address: callerAddress}
	verdict := d.Admit(personRoute("user"), call)
	if !verdict.Passed() || verdict.Actor != (events.Actor{Kind: "user", Name: "shop#00u-sara"}) {
		t.Fatalf("got %+v", verdict)
	}
	ownKindOnly(t, verdict)
	repeat := door.CallRepeat(verdict, personRoute("user"), door.Repeatable{Key: "k", Now: moment()})
	if !strings.HasPrefix(repeat.Scope, "user:shop#00u-sara\x00") {
		t.Errorf("got the repeat scope %q", repeat.Scope)
	}
	refused := d.Admit(personRoute("user"), door.Call{Bearer: mint("other"), Now: moment(), Address: callerAddress})
	if refused.Status != http.StatusUnauthorized || refused.Sentence != door.NoSignIn || refused.Challenge != "Bearer" {
		t.Errorf("got %+v", refused)
	}
	client := d.Admit(personRoute("client"), door.Call{Now: moment(), Address: callerAddress})
	if !strings.Contains(client.Challenge, "resource_metadata") {
		t.Errorf("a client refusal: got %+v", client)
	}
	none := (&door.Door{Limiter: door.NewLimiter()}).Admit(personRoute("user"), call)
	if none.Status != http.StatusUnauthorized {
		t.Errorf("a guard trusting no issuer: got %+v", none)
	}
}

func TestAC21FailedSignInsFromOneAddressAreLimitedAndAnotherAddressIsNot(t *testing.T) {
	d, mint := personDoor(t)
	for range 10 {
		d.Admit(personRoute("user"), door.Call{Bearer: "planted-bad-token", Now: moment(), Address: callerAddress})
	}
	over := d.Admit(personRoute("user"), door.Call{Bearer: mint("app"), Now: moment(), Address: callerAddress})
	if over.Status != http.StatusTooManyRequests || strings.Contains(over.Sentence, "planted") {
		t.Fatalf("got %+v", over)
	}
	other := d.Admit(personRoute("user"), door.Call{Bearer: mint("app"), Now: moment(), Address: "198.51.100.4"})
	if !other.Passed() {
		t.Errorf("another address was limited: %+v", other)
	}
	down := &door.Door{Limiter: door.NewStoredLimiter(unreachable{}), Callers: d.Callers}
	if got := down.Admit(personRoute("user"), door.Call{Bearer: mint("app"), Now: moment()}); got.Status != 503 {
		t.Errorf("a store that does not answer: got %+v", got)
	}
}

func TestAC24ATokenListsOnlyTheSignedInRoutesItVerifiesFor(t *testing.T) {
	d, mint := personDoor(t)
	client := door.Call{Bearer: mint("https://guard.example"), Now: moment()}
	if !d.Sees(personRoute("client"), client) || d.Sees(personRoute("user"), client) {
		t.Error("a client token listed the wrong routes")
	}
	if d.Sees(entries.Route{Auth: entries.Auth{Kind: "api-key"}}, client) || d.Sees(personRoute("client"), door.Call{}) {
		t.Error("a key route or no token was listed")
	}
}
