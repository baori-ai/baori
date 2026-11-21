package callers_test

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
)

const egretJSON = `{"format":1,"issuers":{
"egret":{"issuer":"EGRET_ISSUER","jwks":"EGRET_JWKS","kinds":["user"],"entries":[],"kind":"egret"},
"odd":{"issuer":"EGRET_ISSUER","jwks":"EGRET_JWKS","kinds":["user"],"entries":[],"kind":"saml"}},
"console":{"issuer":"egret","clientId":"","authorize":"EGRET_SIGN_IN","token":"EGRET_EXCHANGE",
"environment":"CONSOLE_ENV","company":"CONSOLE_CO","paneOrigin":"EGRET_APP","idleSeconds":1800}}`

// @obligation AC-21
func TestEgretIsANamedIssuerKind(t *testing.T) {
	config, err := callers.Parse([]byte(egretJSON), envOf(map[string]string{
		"EGRET_ISSUER": "https://egret.example", "EGRET_JWKS": "https://egret.example/keys",
		"EGRET_SIGN_IN": "https://egret.example/console/sign-in", "EGRET_EXCHANGE": "https://egret.example/x",
		"CONSOLE_ENV": envProd, "CONSOLE_CO": companyAcme, "EGRET_APP": "https://app.egret.example",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Issuers) != 1 || !config.Issuers[0].Egret() {
		t.Fatalf("want only the egret issuer, an unknown kind left out: %+v", config.Issuers)
	}
	c := config.Console
	if c == nil || c.ClientID != envProd || c.PaneOrigin != "https://app.egret.example" || c.Idle != 30*time.Minute {
		t.Fatalf("the egret console reads %+v", c)
	}
}

// @obligation AC-30
func TestAGenericIssuerKeepsItsKind(t *testing.T) {
	generic, err := callers.Parse([]byte(signInJSON), envOf(setEnv))
	if err != nil || generic.Issuers[0].Kind != callers.IssuerOIDC || generic.Issuers[0].Egret() {
		t.Fatalf("a generic issuer reads %+v, %v", generic.Issuers, err)
	}
	if (callers.Issuer{}).Window() != callers.DefaultReconfirm {
		t.Fatal("the default window is not five minutes")
	}
}
