package digitalocean_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

type rule func(method, path string) bool

func at(method, contains string) rule {
	return func(m, p string) bool { return m == method && strings.Contains(p, contains) }
}

func endsAt(method, suffix string) rule {
	return func(m, p string) bool { return m == method && strings.HasSuffix(p, suffix) }
}

func isList(method, path string) rule {
	return func(m, p string) bool { return m == method && p == path }
}

type stage int

const (
	fresh0 stage = iota
	located
	attachedAt
	deployedTwice
)

func prepared(t *testing.T, at stage) (*harness, drivertest.Setup, drivers.LocationRef, drivers.EnvironmentRef) {
	t.Helper()
	h, s := fresh(t)
	var location drivers.LocationRef
	var environment drivers.EnvironmentRef
	if at >= located {
		location, _ = h.driver.CreateLocation(t.Context(), s.Location)
	}
	if at >= attachedAt {
		environment, _ = h.driver.AttachEnvironment(t.Context(), location, s.Environment)
	}
	if at >= deployedTwice {
		h.pin(drivertest.Digest(1), true)
		drivertest.Deploy(t, s, environment, 1)
		drivertest.Deploy(t, s, environment, 2)
	}
	return h, s, location, environment
}

type refusal struct {
	name string
	at   stage
	fail rule
	run  step
}

func refusals() []refusal {
	return []refusal{
		{"list projects", fresh0, isList("GET", "/v2/projects"), createLocation},
		{"make project", fresh0, isList("POST", "/v2/projects"), createLocation},
		{"read registry", fresh0, isList("GET", "/v2/registry"), createLocation},
		{"make registry", fresh0, isList("POST", "/v2/registry"), createLocation},
		{"list databases", located, isList("GET", "/v2/databases"), attach},
		{"make database", located, isList("POST", "/v2/databases"), attach},
		{"wait database", located, at("GET", "/v2/databases/"), attach},
		{"list apps", located, isList("GET", "/v2/apps"), attach},
		{"make app", located, isList("POST", "/v2/apps"), attach},
		{"read app back", located, endsAt("GET", "/v2/apps/00003003-0000-4000-8000-000000000003"), attachAny},
		{"wait first deployment", located, at("GET", "/deployments/"), attachSlow},
		{"read firewall", located, endsAt("GET", "/firewall"), attach},
		{"set firewall", located, endsAt("PUT", "/firewall"), attach},
		{"add a setting", attachedAt, at("PUT", "/v2/apps/"), attachWithNewSetting},
		{"update on deploy", attachedAt, at("PUT", "/v2/apps/"), deployThird},
		{"list deployments", deployedTwice, endsAt("GET", "/deployments"), deployThird},
		{"validate rollback", deployedTwice, endsAt("POST", "/rollback/validate"), rollBack},
		{"rollback", deployedTwice, endsAt("POST", "/rollback"), rollBack},
		{"wait rollback", deployedTwice, at("GET", "/deployments/"), rollBack},
		{"list for rollback", deployedTwice, endsAt("GET", "/deployments"), rollBack},
		{"rollback to", deployedTwice, endsAt("GET", "/deployments"), rollBackTo},
		{"scale", attachedAt, at("PUT", "/v2/apps/"), scaleUp},
		{"emergency stop", attachedAt, at("PUT", "/v2/apps/"), emergency},
		{"find app to stop", attachedAt, isList("GET", "/v2/apps"), emergency},
		{"read project tags", attachedAt, at("GET", "/v2/projects/"), remove},
		{"list project resources", attachedAt, endsAt("GET", "/resources"), inventory},
		{"find database to keep", attachedAt, isList("GET", "/v2/databases"), remove},
		{"read registry for login", attachedAt, isList("GET", "/v2/registry"), login},
		{"read credentials", attachedAt, at("GET", "docker-credentials"), login},
	}
}

func TestEveryStepThatDigitalOceanRefusesEndsTheMethodWithAnError(t *testing.T) {
	for _, c := range refusals() {
		t.Run(c.name, func(t *testing.T) {
			h, s, l, e := prepared(t, c.at)
			h.fake.fail = c.fail
			if err := c.run(h, s, l, e); err == nil {
				t.Fatalf("%s: the refusal gave no error", c.name)
			}
		})
	}
}

func TestAnAnswerThatIsNotJSONIsAnErrorNotAGuess(t *testing.T) {
	for _, c := range []struct {
		name  string
		bad   func(method, path string) string
		stage stage
		run   func(h *harness, s drivertest.Setup, l drivers.LocationRef, e drivers.EnvironmentRef) error
	}{
		{"projects", body(isList("GET", "/v2/projects"), "[not json"), fresh0, createLocation},
		{"apps", body(isList("GET", "/v2/apps"), "[not json"), attachedAt, emergency},
		{"deployments", body(endsAt("GET", "/deployments"), "[not json"), deployedTwice, rollBackTo},
		{"resources", body(endsAt("GET", "/resources"), "[not json"), attachedAt, inventory},
		{"credentials", body(at("GET", "docker-credentials"), "[not json"), attachedAt, login},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, s, l, e := prepared(t, c.stage)
			h.fake.garble = c.bad
			if err := c.run(h, s, l, e); err == nil {
				t.Fatalf("%s: a broken answer gave no error", c.name)
			}
		})
	}
}

func TestASlowDeploymentIsPolledUntilItIsActive(t *testing.T) {
	h, s := fresh(t)
	h.fake.slow = true
	environment := drivertest.Attach(t, s)
	if got, _ := h.driver.Current(t.Context(), environment); got != "" && got != drivertest.Digest(0) {
		t.Fatalf("the app runs %s", got)
	}
	if n := h.fake.count("GET", "/v2/apps/"+h.fake.apps[0].id+"/deployments/"); n < 2 {
		t.Fatalf("polled %d times, want at least two", n)
	}
}

func body(match rule, answer string) func(method, path string) string {
	return func(m, p string) string {
		if match(m, p) {
			return answer
		}
		return ""
	}
}
