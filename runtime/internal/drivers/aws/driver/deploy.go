package driver

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/controls/capacity"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/apigw"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/pins"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// ErrScaling refuses scaling the driver will not apply.
var ErrScaling = fmt.Errorf("%w: the scaling is refused", drivers.ErrNotSupported)

func (d *Driver) functions(n names) lambda.Client {
	return lambda.Client{Call: d.client(n.region, lambda.Service, lambda.Service)}
}

// Deploy checks the image's signature against the customer's key before any call, then releases it as a new version
// of the function, points the live alias at it and makes sure the alias has its streaming function address. Earlier
// versions are never removed, so every version a run pins is kept and listed. It changes nothing when too many older
// releases would then hold runs that are not finished (drivers.PinLimitError).
func (d *Driver) Deploy(
	ctx context.Context, environment drivers.EnvironmentRef, image drivers.ImageRef,
) (drivers.Release, error) {
	return d.released(ctx, environment, image, func() (contract.PinnedRuns, error) {
		held := d.waiting(ctx, environment)
		return held, pins.Room(held, image.Digest)
	})
}

// Restore deploys a kept image again whose version AWS no longer holds, as Deploy does. The releases that hold waiting
// runs never hold it back, as it is a rollback.
func (d *Driver) Restore(
	ctx context.Context, environment drivers.EnvironmentRef, image drivers.ImageRef,
) (drivers.Release, error) {
	return d.released(ctx, environment, image, func() (contract.PinnedRuns, error) {
		return d.waiting(ctx, environment), nil
	})
}

func (d *Driver) released(ctx context.Context, environment drivers.EnvironmentRef, image drivers.ImageRef,
	waiting func() (contract.PinnedRuns, error),
) (drivers.Release, error) {
	release, err := d.install(ctx, environment, image, waiting)
	if err == nil {
		d.firstCall(ctx, environment)
	}
	return release, err
}

// waiting is what the runs that are not finished need. A guard that does not say never stops a deploy, as the deploy
// may be its repair, so that is told in the log.
func (d *Driver) waiting(ctx context.Context, environment drivers.EnvironmentRef) contract.PinnedRuns {
	held, err := d.cfg.Pinned(ctx, environment)
	if err != nil {
		d.cfg.Log.Warn("the waiting runs could not be read before the deploy, so the releases they need are not listed",
			slog.String("environment", environment.ID), slog.String("error", err.Error()))
	}
	return held
}

var (
	_ drivers.RoomChecker = (*Driver)(nil)
	_ drivers.Restorer    = (*Driver)(nil)
)

// DeployRoom refuses a release of the digest as Deploy would, before an image is pushed or anything is attached. It
// reads and changes nothing. An environment it cannot find is left to the deploy itself, which says why.
func (d *Driver) DeployRoom(ctx context.Context, at drivers.Location, environment drivers.Environment, digest string,
) error {
	found, there, err := d.FindEnvironment(ctx, at, environment)
	if err != nil || !there {
		return nil //nolint:nilerr // the deploy reads the same environment and gives this error itself
	}
	return pins.Room(d.waiting(ctx, found), digest)
}

// firstCall makes the first call of the version now live, so its guard starts and arms its schedules and its daily
// sweep though nobody calls the agent. The deploy never waits for it and never fails for it: a paused run database
// takes half a minute, and AWS sends the call again when the guard was not ready. One AWS would not take is told in
// the log, and any other call of the agent does the same.
func (d *Driver) firstCall(ctx context.Context, environment drivers.EnvironmentRef) {
	n, err := namesOf(environment)
	if err == nil {
		err = d.functions(n).Tell(ctx, n.function(), json.RawMessage(lambdart.PingEvent))
	}
	if err != nil {
		d.cfg.Log.Warn("the first call of the new version was not taken, so its schedules start at the agent's next call",
			slog.String("environment", environment.ID), slog.String("error", err.Error()))
	}
}

// install is Deploy with the waiting runs read, and the release refused for them, by the caller, once the image and the
// environment are checked.
func (d *Driver) install(ctx context.Context, environment drivers.EnvironmentRef, image drivers.ImageRef,
	waiting func() (contract.PinnedRuns, error),
) (drivers.Release, error) {
	if err := imagesig.CheckImage(d.cfg.Key, image.Repository, image.Digest, image.Payload, image.Signature); err != nil {
		return drivers.Release{}, err
	}
	reference := image.Repository + "@" + image.Digest
	n, err := namesOf(environment)
	if err != nil {
		return drivers.Release{}, err
	}
	held, err := waiting()
	if err != nil {
		return drivers.Release{}, err
	}
	functions := d.functions(n)
	version, err := functions.Release(ctx, n.function(), reference, image.Digest)
	if err != nil {
		return drivers.Release{}, err
	}
	if err := functions.Point(ctx, n.function(), version); err != nil {
		return drivers.Release{}, err
	}
	if err := branchRetries(ctx, functions, n, version); err != nil {
		return drivers.Release{}, err
	}
	if _, err := functions.Address(ctx, n.function()); err != nil {
		return drivers.Release{}, err
	}
	if err := d.allowDoors(ctx, n, functions); err != nil {
		return drivers.Release{}, err
	}
	kept, err := d.kept(ctx, functions, n, image.Digest, held)
	return drivers.Release{Digest: image.Digest, Kept: kept}, err
}

func (d *Driver) allowDoors(ctx context.Context, n names, functions lambda.Client) error {
	gateway := apigw.Client{Call: d.client(n.region, apigw.Service, apigw.Service)}
	for _, door := range []struct{ name, protocol string }{{n.door(), apigw.HTTP}, {n.socket(), apigw.WebSocket}} {
		api, found, err := gateway.Find(ctx, door.name, door.protocol)
		if err != nil || !found {
			return err
		}
		source := "arn:aws:execute-api:" + n.region + ":" + n.account + ":" + api.ID + "/*"
		if err := functions.Allow(ctx, n.function(), "baori-"+api.ID, "apigateway.amazonaws.com", source); err != nil {
			return err
		}
	}
	return nil
}

// kept lists the earlier digests runs still pin that the function still holds as versions.
func (d *Driver) kept(
	ctx context.Context, functions lambda.Client, n names, current string, held contract.PinnedRuns,
) ([]string, error) {
	pinned := pins.Digests(held)
	if len(pinned) == 0 {
		return []string{}, nil
	}
	versions, err := functions.Versions(ctx, n.function())
	if err != nil {
		return nil, err
	}
	kept := []string{}
	for _, held := range versions {
		if held.Description != current && slices.Contains(pinned, held.Description) &&
			!slices.Contains(kept, held.Description) {
			kept = append(kept, held.Description)
		}
	}
	return kept, nil
}

// ApplyScaling caps the lanes, sets the memory and keeps the reserved copies warm; a zero leaves that setting as it
// is, except Reserved, where zero lets every copy sleep. SleepAfter is Lambda's own: a copy sleeps when idle.
func (d *Driver) ApplyScaling(ctx context.Context, environment drivers.EnvironmentRef, scaling drivers.Scaling) error {
	if err := checkScaling(scaling); err != nil {
		return err
	}
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	functions := d.functions(n)
	if scaling.Lanes > 0 {
		if err := functions.Lanes(ctx, n.function(), scaling.Lanes); err != nil {
			return err
		}
	}
	if scaling.MemoryMB > 0 {
		if err := functions.Memory(ctx, n.function(), scaling.MemoryMB); err != nil {
			return err
		}
	}
	return functions.Warm(ctx, n.function(), scaling.Reserved)
}

func checkScaling(scaling drivers.Scaling) error {
	return drivercommon.CheckScaling(scaling, ErrScaling)
}

// Wake starts a copy of the live alias with a wake call and waits until its guard serves, which resumes a paused run
// database. A guard that does not get there is an error.
func (d *Driver) Wake(ctx context.Context, environment drivers.EnvironmentRef) error {
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	_, err = lambda.Client{Call: d.guarded(n)}.Invoke(ctx, n.function(), json.RawMessage(lambdart.PingEvent))
	return err
}

// Sleep removes every warm copy, so nothing runs until the next call.
func (d *Driver) Sleep(ctx context.Context, environment drivers.EnvironmentRef) error {
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	return d.functions(n).Warm(ctx, n.function(), 0)
}

// Pause of one agent or run is a B7 control the runtime console applies in the run database; the driver has no
// cloud lever that narrow, so it answers ErrNotSupported and leaves the control to the console.
func (d *Driver) Pause(context.Context, drivers.EnvironmentRef, drivers.Target) error {
	return drivers.ErrNotSupported
}

// Stop of one agent or run is a B7 control the runtime console applies in the run database, as Pause is.
func (d *Driver) Stop(context.Context, drivers.EnvironmentRef, drivers.Target) error {
	return drivers.ErrNotSupported
}

// EmergencyStop caps the function at the 10 lanes the console needs, never above the cap already set, and removes the
// warm copies, until scaling is applied again; a deploy leaves the cap in place. The console, its sign-in and its
// controls stay reachable. It raises no flag, so new runs are refused only by RaiseStop.
func (d *Driver) EmergencyStop(ctx context.Context, environment drivers.EnvironmentRef) error {
	n, err := namesOf(environment)
	if err != nil {
		return err
	}
	earlier, err := d.functions(n).LanesOf(ctx, n.function())
	if err != nil {
		return err
	}
	if err := d.functions(n).Lanes(ctx, n.function(), capacity.Target(earlier, 0)); err != nil {
		return err
	}
	return d.functions(n).Warm(ctx, n.function(), 0)
}
