package callers_test

import (
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
)

const (
	issuerShop  = "shop"
	envProd     = "prod"
	companyAcme = "acme"
)

func consoleFixture() callers.Console {
	return callers.Console{
		Issuer:      callers.Issuer{Name: issuerShop, URL: appIssuer, Person: personClaim, Kinds: []string{kindUser}},
		ClientID:    consoleClient,
		Environment: envProd,
		Company:     companyAcme,
		Idle:        time.Hour,
		Absolute:    8 * time.Hour,
	}
}

func (f fixture) idToken(t *testing.T, change func(map[string]any)) string {
	t.Helper()
	return f.token(t, func(claims map[string]any) {
		claims["aud"] = consoleClient
		claims["nonce"] = nonceOne
		claims["environment"] = envProd
		claims["company"] = companyAcme
		claims["amr"] = []string{"uv"}
		if change != nil {
			change(claims)
		}
	})
}

// @obligation AC-3
// TestAC3AnExpiredStatementIsRefused proves an ID token whose window closed beyond the time tolerance is refused,
// while one inside the window and its nonce verifies.
func TestAC3AnExpiredStatementIsRefused(t *testing.T) {
	f := newFixture(t)
	console := consoleFixture()
	want := callers.IDCheck{Nonce: nonceOne, Now: at}
	if _, err := f.verifier.VerifyID(f.idToken(t, nil), console, want); err != nil {
		t.Fatalf("a token inside its window was refused: %v", err)
	}
	stale := f.idToken(t, func(claims map[string]any) {
		claims["exp"] = at.Add(-10 * time.Minute).Unix()
		claims["nbf"] = at.Add(-20 * time.Minute).Unix()
	})
	if _, err := f.verifier.VerifyID(stale, console, want); err == nil {
		t.Fatal("an expired statement was not refused")
	}
}

// @obligation AC-4
// TestAC4AWrongEnvironmentFailsClosed proves a statement whose environment is a different one than the console is for
// is refused, so a sign-in for one environment never admits to another.
func TestAC4AWrongEnvironmentFailsClosed(t *testing.T) {
	f := newFixture(t)
	wrong := f.idToken(t, func(claims map[string]any) { claims["environment"] = "staging" })
	if _, err := f.verifier.VerifyID(wrong, consoleFixture(), callers.IDCheck{Nonce: nonceOne, Now: at}); err == nil {
		t.Fatal("a statement for another environment was not refused")
	}
}

// @obligation AC-5
// TestAC5AWrongCompanyFailsClosed proves a statement whose company is a different one than the console is for is
// refused, so a sign-in for one company never admits to another.
func TestAC5AWrongCompanyFailsClosed(t *testing.T) {
	f := newFixture(t)
	wrong := f.idToken(t, func(claims map[string]any) { claims["company"] = "other" })
	if _, err := f.verifier.VerifyID(wrong, consoleFixture(), callers.IDCheck{Nonce: nonceOne, Now: at}); err == nil {
		t.Fatal("a statement for another company was not refused")
	}
}

// @obligation AC-4
// TestAC4AConsoleWithNoScopeFailsClosed proves the audience assertion fails closed both ways: a console config that
// names no environment or no company is refused rather than read, and a verify whose expected scope is empty refuses
// the token rather than skipping the cross-tenant check.
func TestAC4AConsoleWithNoScopeFailsClosed(t *testing.T) {
	f := newFixture(t)
	for _, missing := range []string{`"company":"CONSOLE_CO"`, `"environment":"CONSOLE_ENV"`} {
		text := `{"format":1,"issuers":{"shop":{"issuer":"SHOP_ISSUER","jwks":"SHOP_JWKS","kinds":["user"],` +
			`"entries":["support"]}},"console":{"issuer":"shop","clientId":"CONSOLE_ID","authorize":"AUTH_AT",` +
			`"token":"EXCHANGE_AT",` + missing + `}}`
		if _, err := callers.Parse([]byte(text), envOf(setEnv)); !errors.Is(err, callers.ErrConfig) {
			t.Fatalf("a console missing its scope was read: %v", err)
		}
	}
	unscoped := callers.Console{
		Issuer:   callers.Issuer{Name: issuerShop, URL: appIssuer, Person: personClaim, Kinds: []string{kindUser}},
		ClientID: consoleClient, Idle: time.Hour, Absolute: 8 * time.Hour,
	}
	if _, err := f.verifier.VerifyID(f.idToken(t, nil), unscoped, callers.IDCheck{Nonce: nonceOne, Now: at}); err == nil {
		t.Fatal("a verify with no expected environment or company did not fail closed")
	}
}
