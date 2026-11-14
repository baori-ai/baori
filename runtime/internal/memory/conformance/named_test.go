package conformance

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

type durable struct{ wire.Driver }

func (d durable) Declare() wire.Declaration {
	declared := d.Driver.Declare()
	declared.Durable = true
	return declared
}

// unreached names the calls no check of this suite can see broken, so a driver breaking only them passes.
func unreached() map[string]bool {
	return map[string]bool{"Delete": true}
}

// keptOn is a harness whose driver says it is durable and outlives a restart, since a restart gives it back.
func keptOn(fresh func() wire.Driver) Harness {
	return Harness{
		Fresh:   func() wire.Driver { return durable{Driver: fresh()} },
		Restart: func(d wire.Driver) wire.Driver { return d },
	}
}

func TestAC36TheDriverAndGuardChecksPassOnTheFake(t *testing.T) {
	Driver(t, Harness{Fresh: func() wire.Driver { return fake.New() }})
	Driver(t, keptOn(func() wire.Driver { return fake.New() }))
	Guard(t, func() wire.Driver { return fake.New() })
}

func TestAC36ASessionStoreThatSaysItIsDurableIsNamed(t *testing.T) {
	fresh := func() wire.Driver { return durable{Driver: fake.New()} }
	named := suite.Record(t, func(t suite.T) {
		driverAll(t, Harness{Fresh: fresh})
		guardAll(t, fresh)
	})
	if len(named) == 0 {
		t.Fatalf("a durable session store was named %v", named)
	}
}

func TestAC36ADriverThatBreaksAnyCallIsNamedByTheSuite(t *testing.T) {
	for _, call := range calls() {
		named := 0
		for from := 1; from <= 10; from++ {
			for _, fails := range []bool{true, false} {
				fresh := func() wire.Driver { return &broken{Driver: fake.New(), call: call, from: from, fails: fails} }
				named += len(suite.Record(t, func(t suite.T) { driverAll(t, keptOn(fresh)) }))
				named += len(suite.Record(t, func(t suite.T) { guardAll(t, fresh) }))
			}
		}
		if named == 0 && !unreached()[call] {
			t.Errorf("a driver whose %s breaks passed every check", call)
		}
	}
}

// mixed reads tenant a whatever tenant is asked, and lists records under another subject.
type mixed struct{ wire.Driver }

func (m mixed) Get(ctx context.Context, key wire.Key) (wire.Record, bool, error) {
	key.Tenant = tenantA
	return m.Driver.Get(ctx, key)
}

func (m mixed) ListSubject(ctx context.Context, subject wire.Subject) ([]wire.Record, error) {
	subject.Tenant = tenantA
	listed, err := m.Driver.ListSubject(ctx, subject)
	for i := range listed {
		listed[i].Key.SubjectDigest = "elsewhere"
	}
	return listed, err
}

func TestAC36ADriverThatMixesTenantsOrSubjectsIsNamed(t *testing.T) {
	fresh := func() wire.Driver { return mixed{fake.New()} }
	named := suite.Record(t, func(t suite.T) { driverAll(t, Harness{Fresh: fresh}) })
	if len(named) < 2 {
		t.Fatalf("a driver that mixes tenants was named %v", named)
	}
}
