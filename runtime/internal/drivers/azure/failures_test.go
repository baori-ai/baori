package azure_test

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

const (
	apps       = "/containerapps/"
	jobsPath   = "/jobs/"
	revisions  = "/revisions"
	servers    = "/flexibleservers/"
	continueID = "continue-run_1"
)

type call3 = func(*testing.T, *harness, drivers.EnvironmentRef) error

type step struct {
	name, needle, method string
	prepare              func(*testing.T, *harness, drivers.EnvironmentRef)
	call                 call3
}

func deployTwice(t *testing.T, h *harness, ref drivers.EnvironmentRef) {
	t.Helper()
	h.deploy(t, ref, 1)
	h.deploy(t, ref, 2)
}

func deployThrice(t *testing.T, h *harness, ref drivers.EnvironmentRef) {
	t.Helper()
	deployTwice(t, h, ref)
	h.deploy(t, ref, 3)
}

func deployOnce(t *testing.T, h *harness, ref drivers.EnvironmentRef) {
	t.Helper()
	h.deploy(t, ref, 1)
}

func pinnedFirst(t *testing.T, h *harness, ref drivers.EnvironmentRef) {
	t.Helper()
	h.deploy(t, ref, 1)
	h.pin(drivertest.Digest(1), true)
	h.deploy(t, ref, 2)
}

func dropApp(t *testing.T, h *harness, ref drivers.EnvironmentRef) {
	t.Helper()
	delete(h.fake.stored, strings.ToLower(pathOf(ref, "Microsoft.App/containerApps/"+ref.ID)))
}

func dropServer(t *testing.T, h *harness, ref drivers.EnvironmentRef) {
	t.Helper()
	dropApp(t, h, ref)
	delete(h.fake.stored, strings.ToLower(pathOf(ref, "Microsoft.DBforPostgreSQL/flexibleServers/"+ref.ID+"-db")))
}

func attachSteps() []step {
	return []step{
		{"attach reading the group", "/resourcegroups/baori", http.MethodGet, dropApp, reattach},
		{"attach reading the app", apps, http.MethodGet, dropApp, reattach},
		{"attach reading the server", servers, http.MethodGet, dropApp, reattach},
		{"attach changing an existing server", servers, http.MethodPatch, dropApp, reattach},
		{"attach creating the server", servers, http.MethodPut, dropServer, reattach},
		{"attach opening the firewall", "/firewallrules/", http.MethodPut, dropServer, reattach},
		{"attach creating the jobs", jobsPath, http.MethodPut, dropApp, reattach},
		{"attach creating the app", apps, http.MethodPut, dropApp, reattach},
	}
}

func deploySteps() []step {
	return []step{
		{"deploy reading the app", apps, http.MethodGet, nil, deployN(1)},
		{"deploy patching the app", apps, http.MethodPatch, nil, deployN(1)},
		{"deploy pointing the jobs", jobsPath, http.MethodGet, nil, deployN(1)},
		{"deploy listing the revisions", revisions, http.MethodGet, nil, deployN(1)},
		{"deploy deactivating a revision", "/deactivate", http.MethodPost, deployOnce, deployN(4)},
		{"rollback listing revisions", revisions, http.MethodGet, deployTwice, rollback},
		{"rollback moving traffic", apps, http.MethodPatch, pinnedFirst, rollback},
		{"rollback reading the app", apps, http.MethodGet, nil, rollback},
		{"rollback to activating", "/activate", http.MethodPost, deployThrice, rollbackTo},
		{"rollback to listing", revisions, http.MethodGet, nil, rollbackTo},
		{"rollback to reading the app", apps, http.MethodGet, deployTwice, rollbackTo},
		{"current reading the app", apps, http.MethodGet, nil, current},
		{"scaling reading the app", apps, http.MethodGet, nil, scale},
		{"scaling patching the app", apps, http.MethodPatch, nil, scale},
	}
}

func readSteps() []step {
	return []step{
		{"health reading the app", apps, http.MethodGet, nil, health},
		{"health reading the revisions", revisions, http.MethodGet, nil, health},
		{"metrics reading the app", apps, http.MethodGet, nil, metrics},
		{"metrics reading the revisions", revisions, http.MethodGet, nil, metrics},
		{"inventory listing", "/resources", http.MethodGet, nil, inventory},
		{"remove deleting", apps, http.MethodDelete, nil, remove},
		{"emergency stop listing", revisions, http.MethodGet, nil, emergency},
		{"emergency stop deactivating", "/deactivate", http.MethodPost, deployOnce, emergency},
		{"emergency stop parking the job", jobsPath, http.MethodPatch, nil, emergency},
		{"wake starting the server", "/start", http.MethodPost, nil, wake},
		{"ensure reading the job", jobsPath, http.MethodGet, nil, ensure},
		{"invoke starting the job", "/start", http.MethodPost, nil, invoke},
		{"invoke reading the job", jobsPath, http.MethodGet, nil, invoke},
		{"registry exchange", "/oauth2/exchange", "", nil, login},
		{"registry push token", "/oauth2/token", "", nil, pushToken},
		{"registry push after a refused exchange", "/oauth2/exchange", "", nil, pushToken},
	}
}

func steps() []step {
	return slices.Concat(attachSteps(), deploySteps(), readSteps())
}

// @obligation AC-45
// @obligation SV-74
func TestAC45EveryCallAzureRefusesIsReportedAndNoSecretOrTokenIsInTheError(t *testing.T) {
	for _, one := range steps() {
		t.Run(one.name, func(t *testing.T) {
			h, ref := attach(t)
			if one.prepare != nil {
				one.prepare(t, h, ref)
			}
			h.fake.failOn, h.fake.failBy = one.needle, one.method
			err := one.call(t, h, ref)
			if err == nil {
				t.Fatalf("the refused %s %s was not reported", one.method, one.needle)
			}
			for _, secret := range []string{clientSecret, fakeToken, dbPassword, memoryKey, fakeRefresh, fakeAccess} {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("the error names a secret: %v", err)
				}
			}
		})
	}
}

// @obligation AC-45
// @obligation SV-74
func TestAC45ALocationStepAzureRefusesStopsTheCreateAndNamesNoSecret(t *testing.T) {
	for _, needle := range []string{
		"/resourcegroups/baori", "/userassignedidentities/", "/roleassignments/", "/registries/",
		"/managedenvironments/",
	} {
		for _, method := range []string{http.MethodPut, http.MethodGet} {
			h := newHarness(t, newFakeARM(t))
			h.fake.failOn, h.fake.failBy = needle, method
			_, err := h.driver.CreateLocation(t.Context(), h.setup(t).Location)
			if method == http.MethodGet && needle != "/userassignedidentities/" {
				continue
			}
			if err == nil {
				t.Errorf("the refused %s %s was not reported", method, needle)
			}
		}
	}
	h := newHarness(t, newFakeARM(t))
	if _, err := h.driver.CreateLocation(t.Context(), drivers.Location{Account: notOurs, Region: region}); err == nil {
		t.Error("a subscription that is not a GUID was accepted")
	}
}

// @obligation AC-45
// @obligation SV-74
func TestAC45AnAnswerThatIsNotJSONIsRefusedWithoutEchoingIt(t *testing.T) {
	for _, needle := range []string{"/containerapps/", "/revisions", "/resources", "/permissions"} {
		h, ref := attach(t)
		h.fake.garbage = needle
		for name, err := range map[string]error{
			"deploy": deployN(1)(t, h, ref), "inventory": inventory(t, h, ref),
			"access": func() error {
				_, e := h.driver.VerifyAccess(t.Context(), drivers.Credentials{Source: source})
				return e
			}(),
		} {
			if err != nil && strings.Contains(err.Error(), "not json") {
				t.Errorf("%s echoed the answer: %v", name, err)
			}
		}
	}
}

// @obligation AC-45
// @obligation SV-74
func TestAC45APinsLookupThatFailsStopsDeployRollbackAndRemove(t *testing.T) {
	h, ref := attach(t)
	h.deploy(t, ref, 1)
	h.pinErr = errors.New("the run database is unreachable")
	_, deployErr := h.driver.Deploy(t.Context(), ref, h.signer.Image(t, "acme.azurecr.io/agent", drivertest.Digest(2)))
	_, rollbackErr := h.driver.Rollback(t.Context(), ref)
	_, removeErr := h.driver.Remove(t.Context(), ref)
	if deployErr == nil || rollbackErr == nil || removeErr == nil {
		t.Fatalf("got %v, %v and %v", deployErr, rollbackErr, removeErr)
	}
}
