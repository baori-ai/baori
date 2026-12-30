// Package drivertest is the conformance suite every driver passes: remove never deletes data, deploy keeps the
// versions runs pin and rolls back to them, every cost estimate is labelled an estimate, inventory finds everything
// by tags, an environment keeps its id and its owner, an unsigned, wrong-key or tag-only image is refused before any
// change, and no secret reaches an output. The server driver and the AWS driver run the same checks through Run.
package drivertest

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// T is what a check reports through: a *testing.T, or a recorder that proves a check fails a broken driver.
type T interface {
	Helper()
	Errorf(format string, args ...any)
	Fatalf(format string, args ...any)
	Context() context.Context
}

// PresentCompany and PresentName name the environment whose id PresentID pins.
const (
	PresentCompany = "acme"
	PresentName    = "production"
)

// Setup is one fresh driver and what the suite needs to look around it.
type Setup struct {
	Driver      drivers.Driver
	Location    drivers.Location
	Environment drivers.Environment
	Repository  string
	// PresentID is the id an environment of PresentCompany named PresentName has at Location with no application, as a
	// literal, so no change of the digest moves an environment that is already attached.
	PresentID string
	// Trusted signs with the key the driver trusts; Other signs with a key it does not.
	Trusted, Other *Signer
	// Pin and Unpin mark a digest as pinned, or no longer pinned, by a run.
	Pin, Unpin func(digest string)
	// Rollback moves the front door back to the newest kept release.
	Rollback func(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Release, error)
	// Current is the digest behind the front door.
	Current func(environment drivers.EnvironmentRef) string
	// Deleted names everything the driver deleted; Changes counts every change it made outside itself.
	Deleted func() []string
	Changes func() int
	// Secrets are values that must never reach an output, and Outputs is everything the driver logged or sent.
	Secrets []string
	Outputs func() []string
	// Credentials names where the customer's credentials are read from.
	Credentials drivers.Credentials
}

// Check is one named conformance check.
type Check struct {
	Name string
	Run  func(t T, s Setup)
}

// Checks gives the suite, in order.
func Checks() []Check {
	return []Check{
		{Name: "RemoveNeverDeletesData", Run: RemoveNeverDeletesData},
		{Name: "DeployKeepsPinnedVersions", Run: DeployKeepsPinnedVersions},
		{Name: "EstimateAlwaysLabelled", Run: EstimateAlwaysLabelled},
		{Name: "InventoryByTags", Run: InventoryByTags},
		{Name: "RefusesUnsignedAndWrongKey", Run: RefusesUnsignedAndWrongKey},
		{Name: "NoSecretInOutputs", Run: NoSecretInOutputs},
		{Name: "AC-42 EmptyApplicationKeepsTheID", Run: EmptyApplicationKeepsTheID},
		{Name: "AC-43 ApplicationsShareNothing", Run: ApplicationsShareNothing},
		{Name: "AC-44 AnotherOwnerIsRefusedBeforeAnyWrite", Run: AnotherOwnerIsRefusedBeforeAnyWrite},
		{Name: "AC-44 AnUnownedEnvironmentIsAskedAbout", Run: AnUnownedEnvironmentIsAskedAbout},
	}
}

// Run runs every check against a fresh driver from fresh.
func Run(t *testing.T, fresh func(t T) Setup) {
	t.Helper()
	for _, check := range Checks() {
		t.Run(check.Name, func(t *testing.T) {
			check.Run(t, fresh(t))
		})
	}
}

// Attach creates the location and attaches the environment, failing the check when either is refused.
func Attach(t T, s Setup) drivers.EnvironmentRef {
	t.Helper()
	ctx := t.Context()
	location, err := s.Driver.CreateLocation(ctx, s.Location)
	if err != nil {
		t.Fatalf("CreateLocation: %v", err)
	}
	environment, err := s.Driver.AttachEnvironment(ctx, location, s.Environment)
	if err != nil {
		t.Fatalf("AttachEnvironment: %v", err)
	}
	return environment
}

// Deploy deploys the trusted image of the nth digest, failing the check when it is refused.
func Deploy(t T, s Setup, environment drivers.EnvironmentRef, n int) drivers.Release {
	t.Helper()
	release, err := s.Driver.Deploy(t.Context(), environment, s.Trusted.Image(t, s.Repository, Digest(n)))
	if err != nil {
		t.Fatalf("Deploy of release %d: %v", n, err)
	}
	return release
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func ids(items []drivers.Item) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.ID)
	}
	return out
}
