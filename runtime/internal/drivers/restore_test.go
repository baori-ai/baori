package drivers_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

var errFull = errors.New("too many older releases")

// plain is a driver with no limit; its Deploy gives the digest back.
type plain struct{ drivers.Driver }

func (plain) Deploy(_ context.Context, _ drivers.EnvironmentRef, image drivers.ImageRef) (drivers.Release, error) {
	return drivers.Release{Digest: image.Digest}, nil
}

// limited is a driver whose Deploy is held back and whose Restore is not.
type limited struct{ plain }

func (limited) Deploy(context.Context, drivers.EnvironmentRef, drivers.ImageRef) (drivers.Release, error) {
	return drivers.Release{}, errFull
}

func (l limited) Restore(ctx context.Context, at drivers.EnvironmentRef, image drivers.ImageRef,
) (drivers.Release, error) {
	return l.plain.Deploy(ctx, at, image)
}

// @obligation AC-103
func TestAC103AWayBackIsDeployedPastTheLimitAndWithoutOneAsAnyDeploy(t *testing.T) {
	image := drivers.ImageRef{Digest: "sha256:kept"}
	for name, driver := range map[string]drivers.Driver{"with a limit": limited{}, "with none": plain{}} {
		got, err := drivers.Restore(t.Context(), driver, drivers.EnvironmentRef{}, image)
		if err != nil || got.Digest != image.Digest {
			t.Errorf("AC-103 a driver %s restored %+v, %v", name, got, err)
		}
		got, err = drivers.GoingBack(driver).Deploy(t.Context(), drivers.EnvironmentRef{}, image)
		if err != nil || got.Digest != image.Digest {
			t.Errorf("AC-103 a driver %s went back to %+v, %v", name, got, err)
		}
	}
	if _, err := (limited{}).Deploy(t.Context(), drivers.EnvironmentRef{}, image); !errors.Is(err, errFull) {
		t.Errorf("AC-103 a plain deploy gave %v", err)
	}
}
