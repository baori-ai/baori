package main

import (
	"context"
	"errors"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// StepRemove is the explicit removal of one environment.
const StepRemove = "remove the environment"

// CodeRemoveUnsupported names a target that cannot remove an environment for good yet.
const CodeRemoveUnsupported = "deploy-remove-unsupported"

// forgetter is a driver that removes an environment for good, keeping its data, as the server driver does.
type forgetter interface {
	Forget(context.Context, drivers.EnvironmentRef) (drivers.Removed, error)
}

// remove takes one environment away: its runtime and its connector stop and their records and settings go, so the
// state names it no more. Its data is kept and listed, never deleted. Every other environment is untouched.
func remove(ctx context.Context, target Target, o Options) (Result, error) {
	result := Result{OK: true, Step: StepRemove}
	for _, name := range []string{o.Flags.Environment, o.Flags.Environment + connectorSuffix} {
		driver, environment, err := reach(ctx, target, o, name, nil)
		if err != nil {
			return Result{}, err
		}
		gone, ok := driver.(forgetter)
		if !ok {
			return Result{}, refuse(StepRemove, CodeRemoveUnsupported, "Remove this environment in the target's own "+
				"console; deploy removes environments on a server only.", errors.New("this target cannot remove an "+
				"environment for good"))
		}
		removed, err := gone.Forget(ctx, environment)
		if err != nil {
			return Result{}, refuse(StepRemove, CodeFailed, rerun, err)
		}
		for _, item := range removed.KeptData {
			result.KeptData = append(result.KeptData, item.ID)
		}
	}
	if len(result.KeptData) > 0 {
		result.Message = "Removed " + o.Flags.Environment + ". Its data is kept: " + strings.Join(result.KeptData, ", ") +
			". Delete it yourself only when you no longer need it."
	}
	return result, nil
}
