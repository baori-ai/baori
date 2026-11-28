package server_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/drivers/server"
)

// @obligation AC-19
func TestAC19ForgetDropsOneEnvironmentKeepsItsDataAndLeavesTheOther(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	kept := drivertest.Attach(t, r.setup)
	gone := r.setup
	gone.Environment = drivers.Environment{Name: "staging", Company: company}
	removed := drivertest.Attach(t, gone)
	drivertest.Deploy(t, gone, removed, 2)
	result, err := r.driver.Forget(ctx, removed)
	if err != nil || len(result.Stopped) != 1 || len(result.KeptData) == 0 {
		t.Fatalf("forget gave %+v, %v, want one stop and the data listed", result, err)
	}
	if _, err := r.driver.Health(ctx, removed); !errors.Is(err, server.ErrUnknownEnvironment) {
		t.Fatalf("a forgotten environment still reads back: %v", err)
	}
	if _, err := r.driver.Health(ctx, kept); err != nil {
		t.Fatalf("forgetting staging touched production: %v", err)
	}
	if _, err := r.driver.Forget(ctx, removed); !errors.Is(err, server.ErrUnknownEnvironment) {
		t.Fatalf("forgetting twice gave %v, want ErrUnknownEnvironment", err)
	}
}
