package digitalocean_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/digitalocean"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// @obligation SV-91
// @obligation AC-52
func TestDigitalOceanDriverPassesDrivertestOnHttptestFakes(t *testing.T) {
	drivertest.Run(t, func(t drivertest.T) drivertest.Setup {
		return newHarness(t, newFake(t.(*testing.T)), drivertest.NewSigner(t)).setup(t)
	})
}

func TestNewRefusesACredentialsSourceItDoesNotRead(t *testing.T) {
	_, err := digitalocean.New(digitalocean.Config{Credentials: drivers.Credentials{Source: "file:/tmp/x"}})
	if !errors.Is(err, digitalocean.ErrToken) {
		t.Fatalf("got %v, want ErrToken", err)
	}
	_, err = digitalocean.New(digitalocean.Config{Credentials: drivers.Credentials{Source: "env:"}})
	if !errors.Is(err, digitalocean.ErrToken) {
		t.Fatalf("an empty prefix gave %v, want ErrToken", err)
	}
}

func TestAMissingTokenIsRefusedNamingTheKeyAndNotAValue(t *testing.T) {
	h, s := fresh(t)
	h.config.Env = func(key string) string {
		if key == digitalocean.EndpointKey {
			return h.fake.srv.URL
		}
		return ""
	}
	h.build(t)
	_, err := h.driver.CreateLocation(t.Context(), s.Location)
	if !errors.Is(err, digitalocean.ErrToken) {
		t.Fatalf("got %v, want the token refusal", err)
	}
	if !strings.Contains(err.Error(), digitalocean.TokenKey) {
		t.Fatalf("the error %q does not name the key to set", err)
	}
}

func TestCreateLocationMakesOneProjectAndOneBasicRegistryAndIsRepeatable(t *testing.T) {
	h, s := fresh(t)
	first, err := h.driver.CreateLocation(t.Context(), s.Location)
	if err != nil {
		t.Fatal(err)
	}
	second, err := h.driver.CreateLocation(t.Context(), s.Location)
	if err != nil || first != second {
		t.Fatalf("a second call gave %v, %v, want the same location", second, err)
	}
	if len(h.fake.projects) != 1 || h.fake.registry == "" || h.fake.count("POST", "/v2/registry") != 1 {
		t.Fatalf("made %d projects and registry %q", len(h.fake.projects), h.fake.registry)
	}
	if !strings.Contains(h.fake.projects[0]["description"].(string), "owner") {
		t.Fatalf("the project description is %v, want the location tags", h.fake.projects[0]["description"])
	}
}

func TestCreateLocationRefusesARegionThatIsNotADatabaseRegion(t *testing.T) {
	h, s := fresh(t)
	s.Location.Region = "europe"
	if _, err := h.driver.CreateLocation(t.Context(), s.Location); !errors.Is(err, digitalocean.ErrLocation) {
		t.Fatalf("got %v, want ErrLocation", err)
	}
}

func TestAReferenceThatIsNotALocationOrEnvironmentIsRefused(t *testing.T) {
	h, _ := fresh(t)
	bad := drivers.EnvironmentRef{Location: drivers.LocationRef{ID: "nowhere"}, ID: "baori-x"}
	if _, err := h.driver.Health(t.Context(), bad); !errors.Is(err, digitalocean.ErrLocation) {
		t.Fatalf("a bad location gave %v", err)
	}
	if _, err := h.driver.Inventory(t.Context(), bad.Location); !errors.Is(err, digitalocean.ErrLocation) {
		t.Fatalf("a bad location gave %v for the inventory", err)
	}
	loc := drivers.LocationRef{ID: "fra1:1b2c3d4e-0000-4000-8000-000000000001"}
	foreign := drivers.EnvironmentRef{Location: loc, ID: "other-app"}
	if _, err := h.driver.Health(t.Context(), foreign); !errors.Is(err, digitalocean.ErrLocation) {
		t.Fatalf("a foreign app name gave %v", err)
	}
}
