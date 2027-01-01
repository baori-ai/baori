package azure_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/azure"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

func (f *fakeARM) bodiesWith(secret string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	where := []string{}
	for _, one := range f.calls {
		if strings.Contains(one.body, secret) || strings.Contains(one.path+one.query, secret) {
			where = append(where, one.method+" "+strings.ToLower(one.path))
		}
	}
	return where
}

// @obligation AC-45
// @obligation SV-74
func TestAC45TheClientSecretTravelsOnlyInTheTokenRequestAndTheBearerTokenOnlyInTheHeader(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	for _, where := range h.fake.bodiesWith(clientSecret) {
		if !strings.HasSuffix(where, "/oauth2/v2.0/token") {
			t.Errorf("the client secret reached %s", where)
		}
	}
	if sent := h.fake.bodiesWith(fakeToken); len(sent) != 0 {
		t.Errorf("the bearer token reached a body or an address: %v", sent)
	}
	for _, secret := range []string{dbPassword, memoryKey} {
		for _, where := range h.fake.bodiesWith(secret) {
			if !strings.HasPrefix(where, "PUT ") && !strings.HasPrefix(where, "PATCH ") {
				t.Errorf("a secret reached %s", where)
			}
		}
	}
}

// @obligation AC-45
// @obligation SV-74
func TestAC45AnAppSecretIsOnlyWrittenOnceAndNeverReadBackIntoTheStoredGetAnswers(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	for _, one := range h.fake.calls {
		if one.method == http.MethodPatch && strings.Contains(strings.ToLower(one.path), "/containerapps/") &&
			(strings.Contains(one.body, dbPassword) || strings.Contains(one.body, memoryKey)) {
			t.Errorf("a deploy resent a secret in %s", one.body)
		}
	}
}

// @obligation AC-45
// @obligation SV-74
func TestAC45ASignInThatIsRefusedNamesNeitherTheSecretNorTheTokenInItsError(t *testing.T) {
	f := newFakeARM(t)
	values := envOf(f)
	h := newHarness(t, f)
	bad, err := azure.New(azure.Config{
		Env: func(key string) string {
			if key == "ACME_"+azure.KeySecret {
				return "fake-wrong-secret"
			}
			return values(key)
		},
		Credentials: drivers.Credentials{Source: source}, HTTP: http.DefaultClient, Clock: h.clock,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = bad.CreateLocation(t.Context(), h.setup(t).Location)
	if err == nil || strings.Contains(err.Error(), "fake-wrong-secret") || strings.Contains(err.Error(), clientSecret) ||
		!strings.Contains(err.Error(), "invalid_client") {
		t.Fatalf("got %v, want a refusal that names the OAuth code and no secret", err)
	}
}

// @obligation AC-45
// @obligation SV-74
func TestAC45NoClientSecretSetNamesTheKeysMissingAndNoValue(t *testing.T) {
	f := newFakeARM(t)
	bare, err := azure.New(azure.Config{Env: envOf(f), Credentials: drivers.Credentials{Source: "env:NOBODY_"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = bare.CreateLocation(t.Context(), newHarness(t, f).setup(t).Location)
	for _, key := range []string{azure.KeyTenant, azure.KeyClient, azure.KeySecret} {
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Fatalf("got %v, want %s named", err, key)
		}
	}
	if _, err := azure.New(azure.Config{Credentials: drivers.Credentials{Source: "keyvault"}}); err == nil {
		t.Fatal("a credentials source that is not env was accepted")
	}
}

// @obligation AC-45
// @obligation SV-74
func TestAC45TheRegistryLoginIsHeldInMemoryRedactedAndNeverAWrittenFile(t *testing.T) {
	h, ref := attach(t)
	login, err := h.driver.RegistryLogin(t.Context(), ref.Location)
	if err != nil || login.Refresh.Value != fakeRefresh || login.Username == "" ||
		!strings.HasSuffix(login.Server, ".azurecr.io") {
		t.Fatalf("got %+v %v", login, err)
	}
	printed := fmt.Sprintf("%v %+v %#v", login.Refresh, login, login.Refresh)
	access, err := h.driver.RegistryPushToken(t.Context(), ref.Location, "acme/agent")
	if err != nil || access.Value != fakeAccess || strings.Contains(printed+fmt.Sprint(access), fakeRefresh) ||
		strings.Contains(fmt.Sprint(access), fakeAccess) {
		t.Fatalf("got %v %v and printed %q", access, err, printed)
	}
	if sent := h.fake.bodiesWith("repository%3Aacme%2Fagent%3Apush%2Cpull"); len(sent) != 1 {
		t.Fatalf("the push token was asked for %v", sent)
	}
}

// @obligation AC-45
// @obligation SV-74
func TestAC45ARegistryThatGivesNoTokenOrALocationThatIsNotOursIsRefused(t *testing.T) {
	h, ref := attach(t)
	h.fake.noToken = true
	if _, err := h.driver.RegistryLogin(t.Context(), ref.Location); err == nil {
		t.Error("an exchange with no refresh token was accepted")
	}
	if _, err := h.driver.RegistryPushToken(t.Context(), ref.Location, "acme/agent"); err == nil {
		t.Error("a push token request with no refresh token was accepted")
	}
	if _, err := h.driver.RegistryLogin(t.Context(), drivers.LocationRef{ID: notOurs}); err == nil {
		t.Error("a location that is not subscription:region was accepted")
	}
	if _, err := h.driver.RegistryPushToken(t.Context(), drivers.LocationRef{ID: notOurs}, "x"); err == nil {
		t.Error("a push token for a location that is not ours was accepted")
	}
}

// @obligation AC-45
// @obligation SV-74
func TestAC45RemoveRefusesWhileARunPinsAnImageAndNeverDeletesTheDatabaseOrTheRegistry(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	h.pin(drivertest.Digest(1), true)
	if _, err := h.driver.Remove(t.Context(), ref); err == nil || !strings.Contains(err.Error(), drivertest.Digest(1)) {
		t.Fatalf("got %v, want ErrPinned naming the digest", err)
	}
	h.pin(drivertest.Digest(1), false)
	removed, err := h.driver.Remove(t.Context(), ref)
	if err != nil || len(removed.Stopped) != 3 || len(removed.KeptData) != 2 || len(h.fake.dataDeletions()) != 0 {
		t.Fatalf("got %+v %v and deleted data %v", removed, err, h.fake.dataDeletions())
	}
	again, err := h.driver.Remove(t.Context(), ref)
	if err != nil || len(again.Stopped) != 3 {
		t.Fatalf("a second remove gave %+v %v, want the same pieces counted stopped", again, err)
	}
	if _, err := h.driver.Remove(t.Context(), drivers.EnvironmentRef{ID: "x"}); err == nil {
		t.Error("a reference that is not ours was accepted")
	}
}

// @obligation AC-45
// @obligation SV-74
func TestAC45EveryEstimateIsLabelledAndTheStandingCostIsTheDatabaseStorageAndRegistryAlone(t *testing.T) {
	h, ref := attach(t)
	idle, err := h.driver.EstimateCost(t.Context(), ref, drivers.Scaling{})
	if err != nil || idle.Label != drivers.EstimateLabel || idle.Currency != "USD" ||
		idle.Monthly != azure.StandingMonthly() {
		t.Fatalf("got %+v %v, want the standing cost %v", idle, err, azure.StandingMonthly())
	}
	busy, _ := h.driver.EstimateCost(t.Context(), ref, drivers.Scaling{Lanes: 4, Reserved: 2, MemoryMB: 2048})
	if busy.Label != drivers.EstimateLabel || busy.Monthly <= idle.Monthly || len(busy.Basis) < 4 {
		t.Fatalf("a busier setup gave %+v after %+v", busy, idle)
	}
	if standing := azure.StandingMonthly(); standing < 23 || standing > 26 {
		t.Fatalf("the standing cost is %v, want about 24 dollars", standing)
	}
}

// @obligation AC-45
func TestAnEstimateSaysThatLanesCapTheCopiesAndChangeNoPrice(t *testing.T) {
	h, ref := attach(t)
	one, _ := h.driver.EstimateCost(t.Context(), ref, drivers.Scaling{Lanes: 1})
	eight, err := h.driver.EstimateCost(t.Context(), ref, drivers.Scaling{Lanes: 8})
	if err != nil || one.Monthly != eight.Monthly ||
		!slices.Contains(eight.Basis, "lanes cap how many copies run at once and add no cost") {
		t.Fatalf("1 lane costs %v and 8 lanes %v (%v), on the basis %q", one.Monthly, eight.Monthly, err, eight.Basis)
	}
}
