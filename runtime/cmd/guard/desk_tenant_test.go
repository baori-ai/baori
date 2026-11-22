package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/storewire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runtenant"
)

// tenantAcme is the environment's tenant the tenant proofs start the guard with.
const tenantAcme = "acme"

// tenantRepeatScope is the scope of the idempotency repeat key a run takes in the tenant proofs.
const tenantRepeatScope = "orders"

// tenantDeskKeys is what a run takes on the desk in the tenant proofs: a wake claim, a repeat key and a status card.
func tenantDeskKeys() map[frontdesk.Kind]string {
	return map[frontdesk.Kind]string{
		frontdesk.WakeClaim: frontdesk.WakeScope + "\x00wake-1", frontdesk.WebhookDedup: tenantRepeatScope + "\x00k-1",
		frontdesk.StatusCard: "r1",
	}
}

// takesDeskItems starts the store of s, then has a run take a wake claim, a repeat key and a status card through the
// store the engine is given, and checks the run carries the environment's tenant.
func takesDeskItems(t *testing.T, s *serving) {
	t.Helper()
	if _, err := startStore(context.Background(), s); err != nil {
		t.Fatalf("starting the store: %v", err)
	}
	now := s.clock.Now()
	held, ends := storeOf(*s), now.Add(time.Hour)
	claim := store.Repeat{Scope: frontdesk.WakeScope, Key: "wake-1", Digest: "d", Expires: ends}
	_, claimed, err := held.ClaimRepeat(claim, now)
	if err != nil || !claimed {
		t.Fatalf("the wake claim gave %v %v", claimed, err)
	}
	repeat := store.Repeat{Scope: tenantRepeatScope, Key: "k-1", Digest: "d", RunID: "r1", Expires: ends}
	if err := held.SaveRepeat(repeat); err != nil {
		t.Fatalf("the repeat key gave %v", err)
	}
	if err := held.CreateRun(store.Run{ID: "r1", Agent: refundAgent, Status: store.RunRunning}); err != nil {
		t.Fatalf("creating the run gave %v", err)
	}
	if run, _, err := s.kept.LoadRun("r1"); err != nil || run.Tenant != tenantAcme {
		t.Fatalf("the run carries tenant %q %v, want %s", run.Tenant, err, tenantAcme)
	}
}

func envOfTenant(tenant string) func(string) string {
	return func(key string) string {
		if key == storewire.KeyTenant {
			return tenant
		}
		return ""
	}
}

// @obligation AC-15
// TestTheGuardScopesEveryDeskItemUnderItsTenant starts the store with BAORI_TENANT=acme on the in-process desk: a
// wake claim, a repeat key and a run's status card are each kept under acme and found under no other tenant, and the
// run carries acme.
func TestTheGuardScopesEveryDeskItemUnderItsTenant(t *testing.T) {
	s := servingOn(storeMemory)
	s.env = envOfTenant(tenantAcme)
	takesDeskItems(t, &s)
	for kind, name := range tenantDeskKeys() {
		for tenant, want := range map[string]bool{tenantAcme: true, runtenant.Default: false} {
			_, found, err := s.kept.desk.Get(context.Background(), frontdesk.Key{Tenant: tenant, Kind: kind, Name: name})
			if err != nil || found != want {
				t.Errorf("the %s under %s is found=%v %v, want %v", kind, tenant, found, err, want)
			}
		}
	}
}

// @obligation AC-15
// TestABadTenantStopsTheGuard refuses a BAORI_TENANT that could not scope a desk key, naming the setting.
func TestABadTenantStopsTheGuard(t *testing.T) {
	s := servingOn(storeMemory)
	s.env = envOfTenant("acme:eu")
	if _, err := startStore(context.Background(), &s); err == nil || !strings.Contains(err.Error(), storewire.KeyTenant) {
		t.Fatalf("a bad tenant gave %v", err)
	}
	if tenantIn(serving{}) != runtenant.Default {
		t.Fatalf("a guard with no store kept scopes its desk under %q", tenantIn(serving{}))
	}
}

// @obligation AC-15
// TestTheEmulatorProofOfTheGuardsTenantIsPinned pins the layer 2 proof that runs under dockerproofs against the
// DynamoDB emulator with BAORI_TARGET=aws.
func TestTheEmulatorProofOfTheGuardsTenantIsPinned(t *testing.T) {
	proof, err := os.ReadFile("desk_tenant_dockerproofs_test.go")
	if err != nil {
		t.Fatal(err)
	}
	wants := []string{"//go:build dockerproofs", "func TestOnAWSDeskItemsCarryTheRunTenant(", "@obligation AC-15"}
	for _, want := range wants {
		if !strings.Contains(string(proof), want) {
			t.Errorf("the emulator proof no longer holds %q", want)
		}
	}
}
