package drivertest_test

import (
	"context"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

// reattached is a driver whose attach is changed, with the owner check of the driver it wraps.
type reattached struct {
	drivers.Driver
	attach func(context.Context, drivers.LocationRef, drivers.Environment) (drivers.EnvironmentRef, error)
}

func (r reattached) AttachEnvironment(ctx context.Context, l drivers.LocationRef,
	e drivers.Environment,
) (drivers.EnvironmentRef, error) {
	return r.attach(ctx, l, e)
}

func attaching(change func(drivers.Environment) drivers.Environment) mutate {
	return func(b *broken, _ *drivertest.Setup) {
		inner := b.Driver
		b.Driver = reattached{Driver: inner, attach: func(ctx context.Context, l drivers.LocationRef,
			e drivers.Environment,
		) (drivers.EnvironmentRef, error) {
			return inner.AttachEnvironment(ctx, l, change(e))
		}}
	}
}

func unnamed(e drivers.Environment) drivers.Environment {
	e.Application, e.Project = "", ""
	return e
}

func ownerCases() []brokenCase {
	apart, other := drivertest.ApplicationsShareNothing, drivertest.AnotherOwnerIsRefusedBeforeAnyWrite
	unowned := drivertest.AnUnownedEnvironmentIsAskedAbout
	moved := func() mutate {
		n := 0
		return attaching(func(e drivers.Environment) drivers.Environment {
			n++
			e.Name = fmt.Sprintf("%s-%d", e.Name, n)
			return e
		})
	}
	return []brokenCase{
		{"an id that moved", drivertest.EmptyApplicationKeepsTheID, func(_ *broken, s *drivertest.Setup) {
			s.PresentID = "elsewhere"
		}},
		{"two applications on one environment", apart, attaching(unnamed)},
		{"an attach that makes everything twice", apart, moved()},
		{"no owner of its own", other, attaching(unnamed)},
		{"an id that moves with a later application", other, moved()},
		{"no question about an environment with no owner", unowned, attaching(unnamed)},
		{"a claim that moves an environment", unowned, moved()},
		{"a refused location before an owner check", other, func(b *broken, _ *drivertest.Setup) { b.location = errBroken }},
		{"a refused inventory between applications", apart, func(b *broken, _ *drivertest.Setup) { b.inventory = failItems }},
		{"a refused attach of an application", apart, func(b *broken, _ *drivertest.Setup) { b.attach = errBroken }},
	}
}
