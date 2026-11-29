package digitalocean_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/digitalocean"
)

// @obligation SV-92
// @obligation AC-53
func TestVerifyAccessNamesEachMissingScopeFromItsOwn403Probe(t *testing.T) {
	h, s := fresh(t)
	h.fake.forbidden["/v2/apps"] = true
	h.fake.forbidden["/v2/databases"] = true
	h.fake.forbidden["/v2/monitoring"] = true
	access, err := h.driver.VerifyAccess(t.Context(), s.Credentials)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"app:read", "database:read", "monitoring:read"}
	if !slices.Equal(access.Missing, want) {
		t.Fatalf("missing %v, want %v", access.Missing, want)
	}
}

// @obligation SV-92
// @obligation AC-53
func TestVerifyAccessReadsTheAccountFirstAndNamesAMissingAccountScope(t *testing.T) {
	h, s := fresh(t)
	h.fake.forbidden["/v2/account"] = true
	access, err := h.driver.VerifyAccess(t.Context(), s.Credentials)
	if err != nil || !slices.Equal(access.Missing, []string{"account:read"}) {
		t.Fatalf("got %v, %v, want only account:read missing", access.Missing, err)
	}
	if first := h.fake.sent[0]; first.path != "/v2/account" {
		t.Fatalf("the first call was %s, want /v2/account", first.path)
	}
}

// @obligation SV-92
// @obligation AC-53
func TestVerifyAccessWithEveryScopeNamesNothingMissingAndTreatsNoRegistryYetAsHeld(t *testing.T) {
	h, s := fresh(t)
	access, err := h.driver.VerifyAccess(t.Context(), s.Credentials)
	if err != nil || len(access.Missing) != 0 {
		t.Fatalf("got %v, %v, want nothing missing", access.Missing, err)
	}
}

func TestVerifyAccessRefusesAnUnknownTokenWithoutPrintingIt(t *testing.T) {
	h, s := fresh(t)
	h.fake.token = "another-token"
	_, err := h.driver.VerifyAccess(t.Context(), s.Credentials)
	if !errors.Is(err, digitalocean.ErrToken) || strings.Contains(err.Error(), fakeAccess) {
		t.Fatalf("got %v, want ErrToken with no token in it", err)
	}
}

func TestVerifyAccessReturnsAnUnreachedServiceAsAnError(t *testing.T) {
	h, s := fresh(t)
	h.fake.srv.Close()
	if _, err := h.driver.VerifyAccess(t.Context(), s.Credentials); err == nil {
		t.Fatal("an unreached service gave no error")
	}
}

func TestAProbeThatFailsOutrightIsReturnedNotRead(t *testing.T) {
	h, s := fresh(t)
	h.fake.forbidden["/v2/projects"] = true
	h.fake.token = fakeAccess
	access, err := h.driver.VerifyAccess(t.Context(), drivers.Credentials{Source: s.Credentials.Source})
	if err != nil || !slices.Contains(access.Missing, "project:read") {
		t.Fatalf("got %v, %v", access.Missing, err)
	}
}
