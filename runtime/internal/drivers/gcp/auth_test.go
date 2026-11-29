package gcp_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/gcp"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

func tokenCalls(f *fakeGoogle) int {
	return f.count(func(one sentRequest) bool { return one.path == tokenPath })
}

func partOf(t *testing.T, token string, at int) map[string]any {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(strings.Split(token, ".")[at])
	if err != nil {
		t.Fatalf("reading the token: %v", err)
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

// @obligation SV-82
// @obligation AC-48
func TestAC48TheSignInIsAnRS256JWTFromSignJWTExchangedAtTheGoogleTokenEndpoint(t *testing.T) {
	h, _ := ready(t)
	if _, err := h.driver.VerifyAccess(t.Context(), drivers.Credentials{}); err != nil {
		t.Fatalf("VerifyAccess: %v", err)
	}
	head, claims := partOf(t, h.fake.assertion, 0), partOf(t, h.fake.assertion, 1)
	if head["alg"] != "RS256" || head["kid"] != fakeKeyID {
		t.Errorf("the assertion header is %v, want RS256 with the key id", head)
	}
	issued, expires := claims["iat"].(float64), claims["exp"].(float64)
	if claims["iss"] != account || claims["aud"] != "https://oauth2.googleapis.com/token" ||
		claims["scope"] != "https://www.googleapis.com/auth/cloud-platform" || expires-issued != 3600 {
		t.Errorf("the assertion claims are %v, want the account, the token audience, the scope and one hour", claims)
	}
	if h.fake.tokens == 0 {
		t.Errorf("the fake accepted no token, so the RS256 signature did not verify against the key")
	}
}

func TestAC48TheTokenIsHeldInMemoryAndFetchedAgainShortlyBeforeItExpires(t *testing.T) {
	h, _ := ready(t)
	before := tokenCalls(h.fake)
	for range 3 {
		if _, err := h.driver.VerifyAccess(t.Context(), drivers.Credentials{}); err != nil {
			t.Fatalf("VerifyAccess: %v", err)
		}
	}
	if got := tokenCalls(h.fake); got != before {
		t.Errorf("three calls sent %d more token requests, want none while the token is held", got-before)
	}
	h.clock.advance(56 * time.Minute)
	if _, err := h.driver.VerifyAccess(t.Context(), drivers.Credentials{}); err != nil {
		t.Fatalf("VerifyAccess: %v", err)
	}
	if got := tokenCalls(h.fake); got != before+1 {
		t.Errorf("after 56 minutes there were %d token requests, want one more than %d", got, before)
	}
}

func TestAC48ARefusedTokenIsDroppedAndASecondSignInRuns(t *testing.T) {
	h, _ := ready(t)
	before := tokenCalls(h.fake)
	h.fake.failTimes("POST /v3/projects/acme-project:testIamPermissions", http.StatusUnauthorized, 1)
	if _, err := h.driver.VerifyAccess(t.Context(), drivers.Credentials{}); err != nil {
		t.Fatalf("VerifyAccess: %v", err)
	}
	if got := tokenCalls(h.fake); got != before+1 {
		t.Errorf("a 401 led to %d token requests, want %d", got, before+1)
	}
}

// @obligation SV-82
// @obligation AC-48
func TestAC48VerifyAccessNamesEachPermissionNotGranted(t *testing.T) {
	h, _ := ready(t)
	h.fake.revoke("run.services.update", "cloudsql.instances.create")
	access, err := h.driver.VerifyAccess(t.Context(), drivers.Credentials{})
	if err != nil {
		t.Fatalf("VerifyAccess: %v", err)
	}
	if len(access.Missing) != 2 || access.Missing[0] != "run.services.update" ||
		access.Missing[1] != "cloudsql.instances.create" || len(access.Extra) != 0 {
		t.Errorf("Missing is %v and Extra %v, want exactly the two revoked permissions", access.Missing, access.Extra)
	}
	if got := h.fake.lastAsked(); len(got) != len(gcp.Permissions()) {
		t.Errorf("%d permissions were asked about, want the exact list of %d", len(got), len(gcp.Permissions()))
	}
}

func TestAC48VerifyAccessWithEveryPermissionGrantedNamesNone(t *testing.T) {
	h, _ := ready(t)
	access, err := h.driver.VerifyAccess(t.Context(), drivers.Credentials{})
	if err != nil || len(access.Missing) != 0 {
		t.Errorf("VerifyAccess gave %v and %v, want no missing permission", access, err)
	}
}

func TestAC48VerifyAccessRefusedByTheProjectGivesTheErrorAndNoKey(t *testing.T) {
	h, _ := ready(t)
	h.fake.failOn("POST /v3/projects/", http.StatusForbidden)
	_, err := h.driver.VerifyAccess(t.Context(), drivers.Credentials{})
	if !rest.IsStatus(err, http.StatusForbidden) || strings.Contains(err.Error(), theKey.pem) {
		t.Errorf("VerifyAccess gave %v, want the 403 refusal with no key in it", err)
	}
}

func ecKeyFile(t *testing.T) string {
	t.Helper()
	private, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(private)
	written := string(pem.EncodeToMemory(&pem.Block{Type: pemType, Bytes: der}))
	file, _ := json.Marshal(map[string]string{fieldEmail: account, fieldPrivate: written})
	return string(file)
}

func TestAC48AKeyThatCannotBeUsedIsRefusedNamingTheFixAndHoldingNoKeyText(t *testing.T) {
	cases := map[string]string{
		"none is set": "", "not JSON": "not-json-at-all", "no account email": `{fieldPrivate:"x"}`,
		"not PEM": `{fieldEmail:"a@b",fieldPrivate:"fake-private-text"}`, "an EC key": ecKeyFile(t),
	}
	for name, file := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarnessWith(t, drivertest.NewSigner(t), func(cfg *gcp.Config) {
				cfg.Env = envOf(cfg.Env(gcp.EndpointKey), file)
			})
			_, err := h.driver.VerifyAccess(t.Context(), drivers.Credentials{})
			if !errors.Is(err, gcp.ErrKey) || !strings.Contains(err.Error(), gcp.KeyEnv) ||
				(file != "" && strings.Contains(err.Error(), file)) {
				t.Errorf("got %v, want ErrKey naming %s and holding none of the key text", err, gcp.KeyEnv)
			}
		})
	}
}

func TestAC48ARefusedSignInNamesNoKeyAssertionOrProviderMessage(t *testing.T) {
	h := newHarnessWith(t, drivertest.NewSigner(t), func(cfg *gcp.Config) {
		other := ecKeyFileRSA(t)
		cfg.Env = envOf(cfg.Env(gcp.EndpointKey), other)
	})
	_, err := h.driver.VerifyAccess(t.Context(), drivers.Credentials{})
	if !errors.Is(err, rest.ErrSignIn) {
		t.Fatalf("got %v, want ErrSignIn", err)
	}
	for _, secret := range []string{h.fake.assertion, "bad assertion", fakeKeyID} {
		if secret != "" && strings.Contains(err.Error(), secret) {
			t.Errorf("the error %q holds %q", err, secret)
		}
	}
}

func TestAC48CredentialsSourcesAreEnvOrEnvWithAPrefixAndNothingElse(t *testing.T) {
	for _, source := range []string{"token", "env:", "file:/x"} {
		_, err := gcp.New(gcp.Config{Credentials: drivers.Credentials{Source: source}})
		if !errors.Is(err, gcp.ErrSource) {
			t.Errorf("source %q gave %v, want ErrSource", source, err)
		}
	}
	h := newHarnessWith(t, drivertest.NewSigner(t), func(cfg *gcp.Config) {
		endpoint := cfg.Env(gcp.EndpointKey)
		cfg.Credentials = drivers.Credentials{}
		cfg.Env = func(key string) string {
			return map[string]string{gcp.EndpointKey: endpoint, gcp.KeyEnv: makeKey(t).file}[key]
		}
	})
	if _, err := h.driver.VerifyAccess(t.Context(), drivers.Credentials{}); err != nil {
		t.Errorf("the plain env source gave %v, want the key read from %s", err, gcp.KeyEnv)
	}
}

func TestAC48ATestRunRefusesAnEndpointThatIsNotThisMachine(t *testing.T) {
	h := newHarnessWith(t, drivertest.NewSigner(t), func(cfg *gcp.Config) {
		cfg.Env = envOf("", makeKey(t).file)
	})
	_, err := h.driver.VerifyAccess(t.Context(), drivers.Credentials{})
	if !errors.Is(err, rest.ErrNotLocal) || h.fake.count(func(sentRequest) bool { return true }) != 0 {
		t.Errorf("got %v, want ErrNotLocal and no request sent", err)
	}
}

func ecKeyFileRSA(t *testing.T) string {
	t.Helper()
	private, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKCS8PrivateKey(private)
	written := string(pem.EncodeToMemory(&pem.Block{Type: pemType, Bytes: der}))
	file, _ := json.Marshal(map[string]string{
		fieldEmail: account, fieldPrivate: written, "private_key_id": fakeKeyID, "project_id": project,
	})
	return string(file)
}
