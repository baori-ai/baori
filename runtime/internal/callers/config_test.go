package callers_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
)

const signInJSON = `{"format":1,"issuers":{
"shop":{"issuer":"SHOP_ISSUER","jwks":"SHOP_JWKS","audience":"SHOP_AUD","kinds":["user","client"],
"entries":["support"],"reconfirm":120},
"unset":{"issuer":"UNSET_ISSUER","jwks":"UNSET_JWKS","kinds":["user"],"entries":["support"]}},
"console":{"issuer":"shop","clientId":"CONSOLE_ID","clientSecret":"CONSOLE_CS","authorize":"AUTH_AT",
"token":"EXCHANGE_AT","environment":"CONSOLE_ENV","company":"CONSOLE_CO"}}`

func envOf(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

//nolint:gochecknoglobals // the env every config case reads
var setEnv = map[string]string{
	"SHOP_ISSUER": appIssuer, "SHOP_JWKS": "https://login.shop.example/keys", "SHOP_AUD": appAud,
	"CONSOLE_ID": consoleClient, "CONSOLE_CS": "planted-console-secret", "AUTH_AT": "https://login.shop.example/a",
	"EXCHANGE_AT": "https://login.shop.example/t", "CONSOLE_ENV": envProd, "CONSOLE_CO": companyAcme,
}

func TestAC21TheSignInConfigReadsEachIssuerByEnvKeyAndLeavesAnUnsetOneOut(t *testing.T) {
	config, err := callers.Parse([]byte(signInJSON), envOf(setEnv))
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Issuers) != 1 {
		t.Fatalf("got %+v, want only the set issuer", config.Issuers)
	}
	shop := config.Issuers[0]
	if shop.URL != appIssuer || shop.Person != "sub" || shop.Reconfirm != 2*time.Minute || shop.Audience != appAud {
		t.Errorf("got %+v", shop)
	}
	if config.Console == nil || config.Console.ClientSecret != "planted-console-secret" ||
		config.Console.Issuer.Name != issuerShop {
		t.Errorf("got console %+v", config.Console)
	}
}

func TestAC21ASignInConfigThatCannotBeTrustedIsRefused(t *testing.T) {
	broken := map[string]string{
		"not json":       "{",
		"another format": `{"format":2,"issuers":{}}`,
		"unknown console issuer": `{"format":1,"issuers":{},"console":{"issuer":"shop","clientId":"A",` +
			`"authorize":"B","token":"C"}}`,
	}
	for name, text := range broken {
		if _, err := callers.Parse([]byte(text), envOf(setEnv)); !errors.Is(err, callers.ErrConfig) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	unsetConsole := map[string]string{}
	for key, value := range setEnv {
		unsetConsole[key] = value
	}
	delete(unsetConsole, "EXCHANGE_AT")
	if _, err := callers.Parse([]byte(signInJSON), envOf(unsetConsole)); !errors.Is(err, callers.ErrConfig) {
		t.Errorf("a console with no token endpoint: %v", err)
	}
}

func TestAC21TheSignInFileIsReadFromDiskAndAMissingOneTrustsNoIssuer(t *testing.T) {
	config, err := callers.Load(filepath.Join(t.TempDir(), "signin.json"), envOf(setEnv))
	if err != nil || len(config.Issuers) != 0 || config.Console != nil {
		t.Errorf("a missing file: %+v %v", config, err)
	}
	path := filepath.Join(t.TempDir(), "signin.json")
	if err := os.WriteFile(path, []byte(`{"format":1,"issuers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := callers.Load(path, envOf(setEnv)); err != nil {
		t.Errorf("an empty config: %v", err)
	}
	if _, err := callers.Load(t.TempDir(), envOf(setEnv)); !errors.Is(err, callers.ErrConfig) {
		t.Errorf("a folder: %v", err)
	}
}
