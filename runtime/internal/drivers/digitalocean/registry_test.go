package digitalocean_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestRegistryLoginAsksTheNamedRegistryForReadWriteCredentialsThatExpire(t *testing.T) {
	h, _, _ := attached(t)
	login, err := h.driver.RegistryLogin(t.Context(), 48*time.Hour)
	if err != nil || login.Username != "mock_user" || login.Password.Value != "fake-push-password" {
		t.Fatalf("got %+v, %v", login, err)
	}
	last := h.fake.sent[len(h.fake.sent)-1]
	if !strings.Contains(last.path, "/v2/registries/") || !strings.Contains(last.query, "read_write=true") ||
		!strings.Contains(last.query, "expiry_seconds=86400") {
		t.Fatalf("the call was %s?%s, want read_write and a day at most", last.path, last.query)
	}
	if login.Repository != registry+"/"+h.fake.registry || login.Host != registry {
		t.Fatalf("the login names %s and %s", login.Host, login.Repository)
	}
}

func TestRegistryLoginFallsBackToTheDeprecatedAddressOnlyWhenTheNewOneIsMissing(t *testing.T) {
	h, _, _ := attached(t)
	h.fake.oldCreds = true
	if _, err := h.driver.RegistryLogin(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	last := h.fake.sent[len(h.fake.sent)-1]
	if last.path != "/v2/registry/docker-credentials" || !strings.Contains(last.query, "expiry_seconds=3600") {
		t.Fatalf("the last call was %s?%s, want the deprecated address for an hour", last.path, last.query)
	}
}

func TestRegistryLoginPasswordNeverPrintsAndNeedsARegistry(t *testing.T) {
	h, _, _ := attached(t)
	login, err := h.driver.RegistryLogin(t.Context(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for _, shown := range []string{fmt.Sprint(login), fmt.Sprintf("%+v", login), fmt.Sprintf("%#v", login)} {
		if strings.Contains(shown, "fake-push-password") {
			t.Fatalf("the password was printed: %s", shown)
		}
	}
	h.fake.registry = ""
	if _, err := h.driver.RegistryLogin(t.Context(), time.Hour); err == nil {
		t.Fatal("a missing registry gave a login")
	}
}

func TestNoTokenReachesAnErrorALogOrAnythingSent(t *testing.T) {
	h, s, environment := attached(t)
	h.fake.forbidden["/v2/databases"] = true
	var seen []string
	if _, err := h.driver.VerifyAccess(t.Context(), s.Credentials); err != nil {
		seen = append(seen, err.Error())
	}
	h.fake.token = "rotated"
	if _, err := h.driver.Health(t.Context(), environment); err != nil {
		seen = append(seen, err.Error())
	}
	seen = append(seen, h.outputs()...)
	if len(seen) < 2 {
		t.Fatalf("saw %d outputs, want errors among them", len(seen))
	}
	for _, one := range seen {
		if strings.Contains(one, fakeAccess) {
			t.Fatalf("the token reached an output: %q", one)
		}
	}
}
