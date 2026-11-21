package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

const rerun = "Run the same command again: a rerun is safe and repeats nothing that already took."

// fatal tells the needs without which a deploy cannot go on.
func fatal(missing string) bool {
	return missing == "container engine" || missing == "trusted image key"
}

func reach(ctx context.Context, target Target, o Options) (drivers.Driver, drivers.EnvironmentRef, error) {
	driver, err := target(o)
	if errors.Is(err, errNoEngine) {
		return nil, drivers.EnvironmentRef{}, refuse(StepReach, CodeNoEngine, "Use a deploy command built with the "+
			"container engine, or start the runtime with docker compose.", err)
	}
	if err != nil {
		return nil, drivers.EnvironmentRef{}, refuse(StepReach, CodeAccess, rerun, err)
	}
	access, err := driver.VerifyAccess(ctx, drivers.Credentials{Source: o.Flags.Credentials})
	if err != nil {
		return nil, drivers.EnvironmentRef{}, refuse(StepReach, CodeAccess, rerun, err)
	}
	for _, missing := range access.Missing {
		if fatal(missing) {
			return nil, drivers.EnvironmentRef{}, refuse(StepReach, CodeAccess, "Give the deploy command what is "+
				"missing, then run it again.", fmt.Errorf("missing: %s", strings.Join(access.Missing, ", ")))
		}
	}
	location, err := driver.CreateLocation(ctx, drivers.Location{
		Account: o.Flags.Account, Region: o.Flags.Region, Tags: map[string]string{"baori.company": o.Flags.Company},
	})
	if err != nil {
		return nil, drivers.EnvironmentRef{}, refuse(StepReach, CodeFailed, rerun, err)
	}
	environment, err := driver.AttachEnvironment(ctx, location, drivers.Environment{
		Name: o.Flags.Environment, Company: o.Flags.Company,
	})
	if err != nil {
		return nil, drivers.EnvironmentRef{}, refuse(StepReach, CodeFailed, rerun, err)
	}
	return driver, environment, nil
}

func act(ctx context.Context, f Flags, driver drivers.Driver, environment drivers.EnvironmentRef,
	image drivers.ImageRef,
) (Result, error) {
	switch {
	case f.Estimate:
		estimate, err := driver.EstimateCost(ctx, environment, drivers.Scaling{
			Lanes: f.Lanes, Reserved: f.Reserved, MemoryMB: f.MemoryMB,
		})
		if err != nil {
			return Result{}, refuse(StepDeploy, CodeFailed, rerun, err)
		}
		return Result{OK: true, Step: "estimate", Estimate: estimateOf(estimate)}, nil
	case f.Rollback:
		back, ok := driver.(Rollbacker)
		if !ok {
			return Result{}, refuse(StepDeploy, CodeFailed, "This target cannot roll back.", drivers.ErrNotSupported)
		}
		release, err := back.Rollback(ctx, environment)
		if err != nil {
			return Result{}, refuse(StepDeploy, CodeFailed, "Deploy the release you want by its digest.", err)
		}
		return Result{OK: true, Step: "rollback", Digest: release.Digest, Kept: release.Kept}, nil
	default:
		release, err := driver.Deploy(ctx, environment, image)
		if err != nil {
			return Result{}, refuse(StepDeploy, CodeFailed, rerun, err)
		}
		return Result{OK: true, Step: StepDeploy, Digest: release.Digest, Kept: release.Kept}, nil
	}
}
