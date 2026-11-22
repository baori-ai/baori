package storewire_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/storewire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runtenant"
)

const acme = "acme"

func envWith(tenant string) func(string) string {
	return func(key string) string {
		if key == storewire.KeyTenant {
			return tenant
		}
		return ""
	}
}

// @obligation AC-12
// TestTheEnvironmentsTenantIsNeverEmpty reads the tenant from BAORI_TENANT, the default tenant when it is unset, and
// refuses a name that could not scope a front desk key.
func TestTheEnvironmentsTenantIsNeverEmpty(t *testing.T) {
	for set, want := range map[string]string{"": runtenant.Default, acme: acme, "acme-eu.2_b": "acme-eu.2_b"} {
		if got, err := storewire.TenantOf(envWith(set)); err != nil || got != want {
			t.Errorf("BAORI_TENANT=%q gave %q %v, want %q", set, got, err, want)
		}
	}
	for _, bad := range []string{"-acme", "acme:eu", "a b", strings.Repeat("a", 64)} {
		if got, err := storewire.TenantOf(envWith(bad)); err == nil || got != "" ||
			!strings.Contains(err.Error(), storewire.KeyTenant) {
			t.Errorf("BAORI_TENANT=%q gave %q %v, want refused naming the setting", bad, got, err)
		}
	}
}

// @obligation AC-15
// TestARunWithoutATenantIsCreatedUnderTheEnvironmentsTenant stamps the environment's tenant on a run that names none
// and keeps the tenant of one that does.
func TestARunWithoutATenantIsCreatedUnderTheEnvironmentsTenant(t *testing.T) {
	held := memory.New()
	tenanted := storewire.Tenanted(held, acme)
	runs := []store.Run{{ID: "r1", Status: store.RunRunning}, {ID: "r2", Tenant: "globex", Status: store.RunRunning}}
	for _, run := range runs {
		if err := tenanted.CreateRun(run); err != nil {
			t.Fatalf("creating %s: %v", run.ID, err)
		}
	}
	for id, want := range map[string]string{"r1": acme, "r2": "globex"} {
		run, _, err := held.LoadRun(id)
		if err != nil || run.Tenant != want {
			t.Errorf("%s is kept under %q %v, want %q", id, run.Tenant, err, want)
		}
	}
}
