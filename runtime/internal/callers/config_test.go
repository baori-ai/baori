package callers_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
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

// readmeSignIn is the config/signin.ts example of the entries README, as written there, compiled the way the build
// compiles it: each env() read kept as its key name.
func readmeSignIn(t *testing.T) (string, []byte) {
	t.Helper()
	data, err := os.ReadFile("../../../docs/instructions/entries/README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, after, found := strings.Cut(string(data), "defineSignIn({")
	example, _, closed := strings.Cut(after, "\n})\n")
	if !found || !closed {
		t.Fatal("the entries README has no defineSignIn example")
	}
	text := regexp.MustCompile(`env\('([A-Z0-9_]+)'\)`).ReplaceAllString("{"+example+"}", `"$1"`)
	text = regexp.MustCompile(`'([^']*)'`).ReplaceAllString(text, `"$1"`)
	text = regexp.MustCompile(`(?m)^(\s*)([A-Za-z]+):`).ReplaceAllString(text, `$1"$2":`)
	text = regexp.MustCompile(`,(\s*[}\]])`).ReplaceAllString(text, "$1")
	var spec map[string]any
	if err := json.Unmarshal([]byte(text), &spec); err != nil {
		t.Fatalf("the README example does not compile: %v\n%s", err, text)
	}
	spec["format"] = 1
	compiled, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	return example, compiled
}

// @obligation AC-1004
func TestAC1004TheEntriesReadmeConsoleSignInNamesEnvironmentAndCompanyAndLoads(t *testing.T) {
	example, compiled := readmeSignIn(t)
	if !strings.Contains(example, "environment: env(") || !strings.Contains(example, "company: env(") {
		t.Fatalf("the README console sign-in names no environment or company:\n%s", example)
	}
	env := envOf(map[string]string{ //nolint:gosec // env key names and test addresses, not credentials
		"SHOP_ISSUER": appIssuer, "SHOP_JWKS_URL": "https://issuer.example/jwks", "SHOP_AUDIENCE": appAud,
		"CONSOLE_CLIENT_ID": consoleClient, "SHOP_AUTHORIZE_URL": "https://issuer.example/authorize",
		"SHOP_TOKEN_URL": "https://issuer.example/token", "CONSOLE_ENVIRONMENT": envProd, "CONSOLE_COMPANY": companyAcme,
	})
	config, err := callers.Parse(compiled, env)
	if err != nil || config.Console == nil || config.Console.Environment != envProd ||
		config.Console.Company != companyAcme || len(config.Issuers) != 1 {
		t.Fatalf("the README example loads as %+v (%v), want the console scoped to prod and acme", config, err)
	}
	unscoped := regexp.MustCompile(`,"(environment|company)":"CONSOLE_[A-Z]+"`).ReplaceAllString(string(compiled), "")
	if _, err := callers.Parse([]byte(unscoped), env); !errors.Is(err, callers.ErrConfig) {
		t.Errorf("the example without environment and company still loads: %v", err)
	}
}
