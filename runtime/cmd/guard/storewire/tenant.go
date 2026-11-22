package storewire

import (
	"fmt"
	"regexp"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runtenant"
)

// KeyTenant names the environment's tenant in the guard's environment. Unset, the guard is the default tenant.
const KeyTenant = "BAORI_TENANT"

// tenantPattern is what a tenant name may hold: it is part of every front desk scope and of each run's record.
var tenantPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)

// TenantOf is the environment's tenant: the one every run this guard creates carries and every front desk key it
// writes is scoped under, never empty. A name off the pattern is refused at start in one sentence.
func TenantOf(env func(string) string) (string, error) {
	tenant := env(KeyTenant)
	if tenant == "" {
		return runtenant.Default, nil
	}
	if !tenantPattern.MatchString(tenant) {
		return "", fmt.Errorf("guard: %s must be 1 to 63 letters, digits, dots, dashes or underscores, starting with "+
			"a letter or digit; it names the tenant every run and front desk item is kept under", KeyTenant)
	}
	return tenant, nil
}

// Tenanted gives the store with each run it creates carrying the tenant when the run names none, so a run's tenant
// and the tenant of its front desk items are the same.
func Tenanted(held store.Store, tenant string) store.Store {
	return tenanted{Store: held, tenant: tenant}
}

type tenanted struct {
	store.Store
	tenant string
}

// CreateRun records the run under the environment's tenant when it names none.
func (t tenanted) CreateRun(run store.Run) error {
	if run.Tenant == "" {
		run.Tenant = t.tenant
	}
	return t.Store.CreateRun(run)
}
