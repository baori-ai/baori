package driver

import (
	"context"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// ErrConnector says a connector install failed after the runtime was up. The connector is put back at the release it
// had before, and the runtime is not touched, so a rerun installs only the connector.
var ErrConnector = errors.New("the connector install failed and was rolled back; the runtime was not touched")

// InstallConnector installs the connector into its own environment beside the runtime, through Deploy, so it gets the
// same signature check against the release key before any call. When the install fails, the connector's live alias
// goes back to the release it held before, and the error wraps ErrConnector.
func (d *Driver) InstallConnector(
	ctx context.Context, environment drivers.EnvironmentRef, image drivers.ImageRef,
) (drivers.Release, error) {
	previous, err := d.Current(ctx, environment)
	if err != nil {
		return drivers.Release{}, fmt.Errorf("%w: reading the connector's release: %w", ErrConnector, err)
	}
	release, err := d.Deploy(ctx, environment, image)
	if err == nil {
		return release, nil
	}
	if undo := d.restore(ctx, environment, previous); undo != nil {
		return drivers.Release{}, fmt.Errorf("%w: %w; putting the earlier connector back also failed: %w",
			ErrConnector, err, undo)
	}
	return drivers.Release{}, fmt.Errorf("%w: %w", ErrConnector, err)
}

// restore points the live alias back at the version that holds the previous digest. With no previous release there is
// nothing to put back.
func (d *Driver) restore(ctx context.Context, environment drivers.EnvironmentRef, previous string) error {
	if previous == "" {
		return nil
	}
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	functions := d.functions(n)
	versions, err := functions.Versions(ctx, n.function())
	if err != nil {
		return err
	}
	for _, held := range versions {
		if held.Description == previous && held.Version != latestVersion {
			return functions.Point(ctx, n.function(), held.Version)
		}
	}
	return fmt.Errorf("no version holds the earlier connector %s", previous)
}
