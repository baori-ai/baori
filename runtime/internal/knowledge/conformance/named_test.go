package conformance

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

type durable struct {
	wire.Driver
	meaning bool
}

func (d durable) Declare() wire.Declaration {
	declared := d.Driver.Declare()
	declared.Durable = true
	declared.Abilities.Meaning = d.meaning
	return declared
}

// unreached names the calls no check of this suite can see broken, so a driver breaking only them passes.
func unreached() map[string]bool {
	return map[string]bool{"Declare": true, "SearchMeaning": true}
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

func TestAC36ADriverThatDeclaresOtherwiseIsNamedOrSkipped(t *testing.T) {
	fresh := func() wire.Driver { return durable{Driver: fake.New(), meaning: true} }
	named := suite.Record(t, func(t suite.T) {
		driverAll(t, Harness{Fresh: fresh})
		guardAll(t, fresh)
	})
	if len(named) != 0 {
		t.Fatalf("a driver that declares otherwise was named %v", named)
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

// leaky searches every tenant and drops the subject filter.
type leaky struct{ wire.Driver }

func (l leaky) SearchWords(ctx context.Context, search wire.Search) ([]wire.Passage, error) {
	search.SubjectKind, search.SubjectDigest = "", ""
	var all []wire.Passage
	for _, tenant := range []string{tenantA, tenantB} {
		search.Tenant = tenant
		found, err := l.Driver.SearchWords(ctx, search)
		if err != nil {
			return nil, err
		}
		all = append(all, found...)
	}
	return all, nil
}

// careless answers each passage without its place and with its text cut.
type careless struct{ wire.Driver }

func (c careless) SearchWords(ctx context.Context, search wire.Search) ([]wire.Passage, error) {
	found, err := c.Driver.SearchWords(ctx, search)
	for i := range found {
		found[i] = wire.Passage{Text: found[i].Text[:len(found[i].Text)/2], Address: found[i].Address, Score: found[i].Score}
	}
	return found, err
}

func TestAC36ADriverThatLeaksOrLosesPassagesIsNamed(t *testing.T) {
	for name, fresh := range map[string]func() wire.Driver{
		"leaky":    func() wire.Driver { return leaky{fake.New()} },
		"careless": func() wire.Driver { return careless{fake.New()} },
	} {
		named := suite.Record(t, func(t suite.T) {
			driverAll(t, Harness{Fresh: fresh})
			guardAll(t, fresh)
		})
		if len(named) == 0 {
			t.Errorf("a %s driver passed every check", name)
		}
	}
}
