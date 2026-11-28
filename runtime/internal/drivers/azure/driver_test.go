package azure_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/azure"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

func attach(t *testing.T) (*harness, drivers.EnvironmentRef) {
	t.Helper()
	h := newHarness(t, newFakeARM(t))
	return h, drivertest.Attach(t, h.setup(t))
}

// @obligation AC-41
// @obligation SV-71
func TestAC41TheAzureDriverPassesTheSharedSuiteUnchangedOnTheArmFake(t *testing.T) {
	drivertest.Run(t, func(inner drivertest.T) drivertest.Setup {
		return newHarness(inner, newFakeARM(t)).setup(inner)
	})
}

// @obligation AC-41
// @obligation SV-71
func TestAC41AttachingAnEnvironmentMakesOneOfEachTaggedResourceAndRunningItAgainMakesNoMore(t *testing.T) {
	h, ref := attach(t)
	before := len(h.fake.stored)
	changes := h.fake.changes()
	if _, err := h.driver.AttachEnvironment(t.Context(), ref.Location, h.setup(t).Environment); err != nil {
		t.Fatal(err)
	}
	if len(h.fake.stored) != before || h.fake.changes() != changes {
		t.Fatalf("a second attach changed %d resources and made %d writes", len(h.fake.stored)-before,
			h.fake.changes()-changes)
	}
	items, err := h.driver.Inventory(t.Context(), ref.Location)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, item := range items {
		kinds[item.Kind] = true
	}
	for _, kind := range []string{
		"Microsoft.App/containerApps", "Microsoft.App/jobs", "Microsoft.DBforPostgreSQL/flexibleServers",
		"Microsoft.ContainerRegistry/registries", "Microsoft.App/managedEnvironments",
	} {
		if !kinds[kind] {
			t.Errorf("no tagged %s among %v", kind, kinds)
		}
	}
}

// @obligation AC-41
// @obligation SV-71
func TestAC41TheAppIsOnTheConsumptionPlanInMultipleRevisionModeWithTheSmallestDatabase(t *testing.T) {
	h, ref := attach(t)
	app := h.fake.stored[strings.ToLower(pathOf(ref, "Microsoft.App/containerApps/"+ref.ID))]
	raw := toJSON(app)
	for _, want := range []string{
		`"activeRevisionsMode":"Multiple"`, `"minReplicas":0`, `"BAORI_STORE_MAX_OPEN_CONNS","value":"3"`,
		`"command":["/var/task/bootstrap"]`, `"image":"` + baseImage + `"`,
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("the app lacks %s: %s", want, raw)
		}
	}
	serverPath := "Microsoft.DBforPostgreSQL/flexibleServers/" + ref.ID + "-db"
	server := toJSON(h.fake.stored[strings.ToLower(pathOf(ref, serverPath))])
	if !strings.Contains(server, `"name":"Standard_B1ms"`) || !strings.Contains(server, `"tier":"Burstable"`) {
		t.Errorf("the database is not the smallest Burstable size: %s", server)
	}
}

// @obligation AC-45
func TestAC45TheAppAndJobsReadTheWholeDatabaseURLFromASecretAndNoPlainSettingHoldsThePassword(t *testing.T) {
	h, ref := attach(t)
	app := h.fake.stored[strings.ToLower(pathOf(ref, "Microsoft.App/containerApps/"+ref.ID))]
	for _, raw := range []string{toJSON(app), h.job(ref, "-due"), h.job(ref, "-run")} {
		if !strings.Contains(raw, `{"name":"BAORI_DATABASE_URL","secretRef":"database-url"}`) ||
			strings.Contains(raw, "BAORI_FRONT_DESK") || strings.Contains(raw, "BAORI_DB_") ||
			strings.Contains(raw, `"value":"`+dbPassword) {
			t.Errorf("the settings are %s", raw)
		}
	}
	url := `{"name":"database-url","value":"postgres://baori:` + dbPassword + "@" + ref.ID +
		`-db.postgres.database.azure.com:5432/postgres"}`
	if written := h.fake.bodiesWith(url); len(written) != 3 {
		t.Errorf("the whole url secret was written to %v, want the app and its two jobs", written)
	}
}

// @obligation AC-41
// @obligation SV-71
func TestAC41AnAttachWithNoBaseImageIsRefusedNamingTheSetting(t *testing.T) {
	h := newHarness(t, newFakeARM(t))
	made, err := azure.New(azure.Config{Env: envOf(h.fake), Credentials: drivers.Credentials{Source: source}})
	if err != nil {
		t.Fatal(err)
	}
	location, err := made.CreateLocation(t.Context(), h.setup(t).Location)
	if err != nil {
		t.Fatal(err)
	}
	_, err = made.AttachEnvironment(t.Context(), location, h.setup(t).Environment)
	if err == nil || !strings.Contains(err.Error(), azure.KeyBaseImage) {
		t.Fatalf("got %v, want a refusal naming %s", err, azure.KeyBaseImage)
	}
}

// @obligation AC-41
// @obligation SV-71
func TestAC41AReferenceThatIsNotThisDriversIsRefused(t *testing.T) {
	h := newHarness(t, newFakeARM(t))
	for _, ref := range []drivers.EnvironmentRef{
		{Location: drivers.LocationRef{ID: notOurs}, ID: "baori-x"},
		{Location: drivers.LocationRef{ID: subscription + ":" + region}, ID: "not-ours"},
	} {
		if _, err := h.driver.Health(t.Context(), ref); err == nil {
			t.Errorf("Health of %+v was accepted", ref)
		}
	}
	if _, err := h.driver.Inventory(t.Context(), drivers.LocationRef{ID: notOurs}); err == nil {
		t.Error("an inventory of a location that is not subscription:region was accepted")
	}
}
