package gcp_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/gcp"
)

func TestAC49HealthIsLiveWhenReadyNotDeployedWithNoRevisionFailedOrMissing(t *testing.T) {
	h, ref := ready(t)
	cases := []struct {
		name   string
		change func(doc)
		want   string
	}{
		{"ready", func(doc) {}, gcp.HealthLive},
		{"no revision yet", func(s doc) { s["latestReadyRevision"] = "" }, gcp.HealthNotLive},
		{"failed", func(s doc) { s["terminalCondition"] = doc{"state": "CONDITION_FAILED"} }, gcp.HealthFailed},
	}
	for _, c := range cases {
		h.fake.edit(func(f *fakeGoogle) { c.change(f.services[serviceName(ref)]) })
		got, err := h.driver.Health(t.Context(), ref)
		if err != nil || got.Code != c.want || (c.want == gcp.HealthLive && got.LastSeen.IsZero()) {
			t.Errorf("%s: Health gave %+v and %v, want %s", c.name, got, err, c.want)
		}
	}
	h.fake.edit(func(f *fakeGoogle) { delete(f.services, serviceName(ref)) })
	if got, err := h.driver.Health(t.Context(), ref); err != nil || got.Code != gcp.HealthMissing {
		t.Errorf("with no service Health gave %+v and %v, want missing", got, err)
	}
	h.fake.failOn("GET /v2/", http.StatusForbidden)
	if _, err := h.driver.Health(t.Context(), ref); err == nil {
		t.Errorf("Health hid a 403 refusal")
	}
}

func TestAC49MetricsSumsTheRequestsOfTheLastHourAndReportsTheCapOnCopies(t *testing.T) {
	h, ref := ready(t)
	h.fake.edit(func(f *fakeGoogle) {
		f.series = []any{
			doc{"points": []any{doc{fieldValue: doc{fieldInt64: "40"}}, doc{fieldValue: doc{fieldInt64: "2"}}}},
			doc{"points": []any{doc{fieldValue: doc{fieldInt64: "8"}}}},
		}
	})
	got, err := h.driver.Metrics(t.Context(), ref)
	if err != nil || got["requests_last_hour"] != 50 || got["max_lanes"] != 10 {
		t.Fatalf("Metrics gave %v and %v, want 50 requests and a cap of 10", got, err)
	}
	asked := h.fake.sent(http.MethodGet, "/timeSeries")[0].query
	if !strings.Contains(asked, "run.googleapis.com%2Frequest_count") || !strings.Contains(asked, ref.ID) {
		t.Errorf("the metrics query is %q, want the request count of this service", asked)
	}
	h.fake.edit(func(f *fakeGoogle) { delete(f.services[serviceName(ref)]["template"].(doc), "scaling") })
	if got, _ := h.driver.Metrics(t.Context(), ref); got["max_lanes"] != -1 {
		t.Errorf("with no cap Metrics gave %v, want -1", got["max_lanes"])
	}
}

//nolint:gocyclo // one scenario, read top to bottom
func TestAC49InventoryReadsEveryPageKeepsOnlyManagedResourcesInTheRegionAndDecodesTheSchedulerTags(t *testing.T) {
	h, ref := ready(t)
	h.fake.edit(func(f *fakeGoogle) {
		parent := "projects/" + project + "/locations/" + region
		for _, id := range []string{"a", "b", "c"} {
			f.services[parent+"/services/other-"+id] = doc{
				fieldName:   parent + "/services/other-" + id,
				fieldLabels: doc{"baori-managed": "true", "owner": company},
			}
		}
		f.services[parent+"/services/unrelated"] = doc{fieldName: parent + "/services/unrelated", fieldLabels: doc{"x": "y"}}
		f.instances["elsewhere"] = doc{
			fieldName: "elsewhere", "region": "us-east1",
			"settings": doc{"userLabels": doc{"baori-managed": "true"}},
		}
	})
	items, err := h.driver.Inventory(t.Context(), ref.Location)
	if err != nil {
		t.Fatalf("Inventory: %v", err)
	}
	kinds := map[string]int{}
	for _, item := range items {
		kinds[item.Kind]++
		if item.ID == "unrelated" || item.ID == "elsewhere" {
			t.Errorf("the inventory holds %s, which is not a managed resource of this location", item.ID)
		}
		if item.Kind == gcp.KindTick && item.Tags["owner"] != company {
			t.Errorf("the scheduler job carries %v, want the tags kept in its description", item.Tags)
		}
	}
	if kinds[gcp.KindService] != 4 || kinds[gcp.KindJob] != 2 || kinds[gcp.KindDatabase] != 1 ||
		kinds[gcp.KindRepository] != 1 || kinds[gcp.KindTick] != 1 {
		t.Errorf("the inventory holds %v, want every page of every API", kinds)
	}
}

func TestAC49InventoryRefusesABadLocationAndGivesAnAPIRefusal(t *testing.T) {
	h, ref := ready(t)
	if _, err := h.driver.Inventory(t.Context(), drivers.LocationRef{ID: "nowhere"}); !errors.Is(err, gcp.ErrLocation) {
		t.Errorf("got %v, want ErrLocation", err)
	}
	h.fake.failOn("GET /v1/projects/"+project+"/instances", http.StatusForbidden)
	if _, err := h.driver.Inventory(t.Context(), ref.Location); err == nil {
		t.Errorf("Inventory hid a refused list")
	}
}

func TestAC49CreateLocationMakesTheDockerRepositoryOnceLabelledWithTheLocationTags(t *testing.T) {
	h := newHarness(t, drivertest.NewSigner(t))
	location := drivers.Location{Account: project, Region: region, Tags: map[string]string{"Owner": "ACME"}}
	for range 2 {
		got, err := h.driver.CreateLocation(t.Context(), location)
		if err != nil || got.ID != project+":"+region {
			t.Fatalf("CreateLocation gave %v and %v", got, err)
		}
	}
	made := h.fake.repos[repoName()]
	labels := made[fieldLabels].(doc)
	if len(h.fake.repos) != 1 || labels["owner"] != "acme" || labels["baori-managed"] != labelTrue {
		t.Errorf("the repositories are %v, want one with the cleaned labels", h.fake.repos)
	}
	badProject := drivers.Location{Account: "X", Region: region}
	if _, err := h.driver.CreateLocation(t.Context(), badProject); !errors.Is(err, gcp.ErrLocation) {
		t.Errorf("got %v, want ErrLocation for a bad project", err)
	}
}

func TestAC49TheRegistryLoginIsTheOAuthUserWithTheTokenInMemoryAndPrintsRedacted(t *testing.T) {
	h := newHarness(t, drivertest.NewSigner(t))
	auth, err := h.driver.RegistryLogin(t.Context(), region)
	if err != nil || auth.User != "oauth2accesstoken" || auth.Host != "europe-west1-docker.pkg.dev" ||
		auth.Password() != accessToken {
		t.Fatalf("RegistryLogin gave %v and %v", auth, err)
	}
	if strings.Contains(sprint(auth), accessToken) || strings.Contains(formatAll(auth), accessToken) {
		t.Errorf("the token printed: %s", sprint(auth))
	}
	if got := gcp.ImageRepository(project, region, "agent"); got != repository {
		t.Errorf("ImageRepository gave %q, want %q", got, repository)
	}
	h.fake.failOn(tokenPath, http.StatusBadRequest)
	h.driver, _ = gcp.New(gcp.Config{Env: envOf(h.fake.server.URL, "")})
	if _, err := h.driver.RegistryLogin(t.Context(), region); err == nil {
		t.Errorf("RegistryLogin hid a failed sign-in")
	}
}
