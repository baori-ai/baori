package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// recorder is a driver that keeps the name of every call that would create, attach or deploy.
type recorder struct {
	drivers.Driver
	missing []string
	calls   *[]string
	asked   *drivers.Scaling
}

func (r recorder) VerifyAccess(context.Context, drivers.Credentials) (drivers.Access, error) {
	return drivers.Access{Missing: r.missing}, nil
}

func (r recorder) CreateLocation(context.Context, drivers.Location) (drivers.LocationRef, error) {
	*r.calls = append(*r.calls, "CreateLocation")
	return drivers.LocationRef{ID: "l"}, nil
}

func (r recorder) AttachEnvironment(context.Context, drivers.LocationRef, drivers.Environment) (
	drivers.EnvironmentRef, error,
) {
	*r.calls = append(*r.calls, "AttachEnvironment")
	return drivers.EnvironmentRef{ID: "e"}, nil
}

func (r recorder) Deploy(context.Context, drivers.EnvironmentRef, drivers.ImageRef) (drivers.Release, error) {
	*r.calls = append(*r.calls, "Deploy")
	return drivers.Release{}, nil
}

func (r recorder) EstimateCost(_ context.Context, _ drivers.EnvironmentRef, asked drivers.Scaling) (
	drivers.Estimate, error,
) {
	*r.asked = asked
	return drivers.Estimate{Label: drivers.EstimateLabel, Currency: "EUR", Basis: []string{"a basis"}}, nil
}

// @obligation AC-18
// TestAC18AnEstimateCreatesAttachesAndDeploysNothing proves deploy --estimate only checks the access and asks for the
// figure, with the scaling it was given, whether the access is there or not.
func TestAC18AnEstimateCreatesAttachesAndDeploysNothing(t *testing.T) {
	for name, c := range map[string]struct {
		missing []string
		code    int
	}{
		"access allowed": {code: 0},
		"access refused": {missing: []string{"container engine"}, code: exitRefused},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			var calls []string
			var asked drivers.Scaling
			b.deps.Targets["recorded"] = func(Options) (drivers.Driver, error) {
				return recorder{missing: c.missing, calls: &calls, asked: &asked}, nil
			}
			result, code, _ := b.run(t, b.args(targetFlag, "recorded", estimate, "--lanes", "4", "--reserved", "2",
				"--memory-mb", "2048"))
			if code != c.code || len(calls) != 0 {
				t.Fatalf("the estimate gave %d %+v and made the calls %v, want %d and none", code, result, calls, c.code)
			}
			if want := (drivers.Scaling{Lanes: 4, Reserved: 2, MemoryMB: 2048}); code == 0 && asked != want {
				t.Errorf("the estimate asked for %+v, want %+v", asked, want)
			}
			if code != 0 && (result.Code != CodeAccess || result.Step != StepReach) {
				t.Errorf("a refused access gave %+v", result)
			}
		})
	}
}

// @obligation AC-18
// TestAC18AServerEstimateWritesNoState proves an estimate of a server that holds nothing yet leaves no state file.
func TestAC18AServerEstimateWritesNoState(t *testing.T) {
	b := newBench(t)
	if result, code, _ := b.run(t, b.args(estimate)); code != 0 || result.Estimate == nil {
		t.Fatalf("the estimate gave %d %+v", code, result)
	}
	if _, err := os.Stat(filepath.Join(b.dir, "state.json")); !os.IsNotExist(err) {
		t.Errorf("the estimate left a state file: %v", err)
	}
	if calls := b.seen(); !slices.Equal(calls, []string{}) {
		t.Errorf("the estimate touched the engine: %v", calls)
	}
}
