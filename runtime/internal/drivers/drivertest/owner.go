package drivertest

import (
	"context"
	"errors"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

const (
	storefront = "storefront"
	desk       = "desk"
	setupLine  = "attaching %s: %v"
)

// ids of what a location holds now, failing the check when it cannot be read.
func inventoryIDs(t T, s Setup, location drivers.LocationRef) []string {
	t.Helper()
	items, err := s.Driver.Inventory(t.Context(), location)
	if err != nil {
		t.Fatalf("Inventory: %v", err)
	}
	return ids(items)
}

func locate(t T, s Setup) drivers.LocationRef {
	t.Helper()
	location, err := s.Driver.CreateLocation(t.Context(), s.Location)
	if err != nil {
		t.Fatalf("CreateLocation: %v", err)
	}
	return location
}

func owned(s Setup, application, project string) drivers.Environment {
	environment := s.Environment
	environment.Application, environment.Project = application, project
	return environment
}

func attachAs(t T, s Setup, location drivers.LocationRef, environment drivers.Environment) string {
	t.Helper()
	ref, err := s.Driver.AttachEnvironment(t.Context(), location, environment)
	if err != nil {
		t.Fatalf(setupLine, environment.Application+environment.Project, err)
	}
	return ref.ID
}

// EmptyApplicationKeepsTheID proves an environment with no application has the id it always had, PresentID.
func EmptyApplicationKeepsTheID(t T, s Setup) {
	t.Helper()
	environment := s.Environment
	environment.Company, environment.Name = PresentCompany, PresentName
	if got := attachAs(t, s, locate(t, s), environment); got != s.PresentID {
		t.Errorf("an environment with no application has the id %s, want %s", got, s.PresentID)
	}
}

// ApplicationsShareNothing proves two applications with one company and environment name are attached apart, that a
// second attach makes nothing twice, and that the parts of an id never run into each other.
func ApplicationsShareNothing(t T, s Setup) {
	t.Helper()
	location := locate(t, s)
	before := inventoryIDs(t, s, location)
	first := attachAs(t, s, location, owned(s, storefront, storefront))
	one := inventoryIDs(t, s, location)
	second := attachAs(t, s, location, owned(s, desk, desk))
	both := inventoryIDs(t, s, location)
	made, more := len(one)-len(before), len(both)-len(one)
	if first == second || made == 0 || made != more {
		t.Errorf("the ids are %s and %s, the first made %d resources and the second %d of its own", first, second, made, more)
	}
	again := attachAs(t, s, location, owned(s, storefront, storefront))
	if now := inventoryIDs(t, s, location); again != first || len(now) != len(both) {
		t.Errorf("attaching again gave %s with %d resources, want %s with %d", again, len(now), first, len(both))
	}
	left, right := owned(s, "a-b", ""), owned(s, "a", "")
	left.Name, right.Name = "c", "b-c"
	if a, b := attachAs(t, s, location, left), attachAs(t, s, location, right); a == b {
		t.Errorf("a-b with c and a with b-c share the id %s", a)
	}
}

func refusedUnwritten(t T, s Setup, location drivers.LocationRef, environment drivers.Environment, want error) {
	t.Helper()
	before := s.Changes()
	_, err := s.Driver.AttachEnvironment(t.Context(), location, environment)
	if !errors.Is(err, want) || s.Changes() != before {
		t.Errorf("attaching as %q of %q gave %v after %d changes, want %v and none", environment.Application,
			environment.Project, err, s.Changes()-before, want)
	}
	checker, ok := s.Driver.(drivers.OwnerChecker)
	if !ok {
		t.Errorf("the driver cannot say whose an environment is before a write")
		return
	}
	if err := checker.CheckOwner(context.WithoutCancel(t.Context()), s.Location, environment); !errors.Is(err, want) ||
		s.Changes() != before {
		t.Errorf("CheckOwner gave %v after %d changes, want %v and none", err, s.Changes()-before, want)
	}
}

// AnotherOwnerIsRefusedBeforeAnyWrite proves an attach never lands on an environment of another owner, nor on the
// project's own under another application, and that an environment the project has keeps its id whatever is named.
func AnotherOwnerIsRefusedBeforeAnyWrite(t T, s Setup) {
	t.Helper()
	location := locate(t, s)
	plain := attachAs(t, s, location, owned(s, "", storefront))
	refusedUnwritten(t, s, location, owned(s, "", desk), drivers.ErrOtherOwner)
	if got := attachAs(t, s, location, owned(s, "late", storefront)); got != plain {
		t.Errorf("naming an application later moved %s to %s", plain, got)
	}
	attachAs(t, s, location, owned(s, "own", desk))
	refusedUnwritten(t, s, location, owned(s, "other", desk), drivers.ErrOtherOwner)
	kept := owned(s, "own", "")
	kept.Attached = plain
	refusedUnwritten(t, s, location, kept, drivers.ErrOtherOwner)
}

// AnUnownedEnvironmentIsAskedAbout proves an environment made before owner tags is refused until a person claims it,
// is then held by that owner alone, and goes on for a caller that kept its id.
func AnUnownedEnvironmentIsAskedAbout(t T, s Setup) {
	t.Helper()
	location := locate(t, s)
	plain := attachAs(t, s, location, owned(s, "", ""))
	refusedUnwritten(t, s, location, owned(s, "", storefront), drivers.ErrUnclaimed)
	kept := owned(s, desk, "")
	kept.Attached = plain
	before := len(inventoryIDs(t, s, location))
	if got := attachAs(t, s, location, kept); got != plain || len(inventoryIDs(t, s, location)) != before {
		t.Errorf("attaching again on the kept id %s gave %s, or made something twice", plain, got)
	}
	claimed := owned(s, "", storefront)
	claimed.Claim = true
	if got := attachAs(t, s, location, claimed); got != plain {
		t.Errorf("claiming %s moved it to %s", plain, got)
	}
	if got := attachAs(t, s, location, owned(s, "", storefront)); got != plain {
		t.Errorf("the claimed %s was attached as %s", plain, got)
	}
	refusedUnwritten(t, s, location, owned(s, "", desk), drivers.ErrOtherOwner)
}
