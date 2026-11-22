package runtenant_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runtenant"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
)

// @obligation AC-1
// TestTheRunTenantHalfOfVersion14RerunsAndHasAWayDown holds every statement re-runnable on both engines and gives a
// way down for each; the migration itself is proven on both stores by learntable's version 14 tests.
func TestTheRunTenantHalfOfVersion14RerunsAndHasAWayDown(t *testing.T) {
	for _, nanos := range []string{"INTEGER", "BIGINT"} {
		steps := runtenant.Steps(nanos)
		if len(steps) == 0 || len(storetest.NotRerunnable([][]string{steps})) != 0 {
			t.Errorf("the %s steps %v are empty or not re-runnable", nanos, steps)
		}
	}
	for _, statement := range runtenant.Down() {
		if !strings.HasPrefix(statement, "DROP ") && !strings.Contains(statement, " DROP COLUMN ") {
			t.Errorf("the way down %q drops nothing", statement)
		}
	}
}

func TestARunWithoutATenantIsTheDefaultTenant(t *testing.T) {
	if runtenant.Default != memory.DefaultTenant || !strings.Contains(runtenant.Steps("")[0], "'default'") {
		t.Errorf("the run tenant default %q is not memory's default tenant %q", runtenant.Default, memory.DefaultTenant)
	}
}
