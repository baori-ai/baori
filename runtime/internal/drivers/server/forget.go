package server

import (
	"context"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// Forget removes one environment for good: it stops what runs, as Remove does, then deletes the environment's record
// with its settings, so the state names it no more. The data it kept (the run database and the volumes) is never
// deleted; Forget lists it, and deleting it is the customer's own explicit step. Every other environment is untouched.
func (d *Driver) Forget(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Removed, error) {
	removed, err := d.Remove(ctx, environment)
	if err != nil {
		return drivers.Removed{}, err
	}
	err = d.change(func(s *Snapshot) error {
		delete(s.Environments, environment.ID)
		return nil
	})
	return removed, err
}
