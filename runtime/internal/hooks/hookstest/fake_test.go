package hookstest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/hooks/hookstest"
)

// @obligation AC-6
// TestHooksFakePassesConformance runs the one Versions and Home suite against the in-memory fakes.
func TestHooksFakePassesConformance(t *testing.T) {
	hookstest.RunVersions(t, hookstest.VersionsHarness{
		Fresh: func(*testing.T) hooks.Versions { return hookstest.NewVersions() },
	})
	hookstest.RunHome(t, hookstest.HomeHarness{Fresh: func(*testing.T) hooks.Home { return hookstest.NewHome() }})
}

// @obligation AC-6
// TestAnUnreachableFakeHomeAnswersNothing holds every call of an unreachable home to ErrHomeUnreachable.
func TestAnUnreachableFakeHomeAnswersNothing(t *testing.T) {
	ctx, home := context.Background(), hookstest.NewHome()
	if _, _, err := home.List(ctx, "policies", "bad"); err == nil {
		t.Error("a forged cursor was read")
	}
	if page, next, err := home.List(ctx, "policies", "9"); len(page) != 0 || next != "" || err != nil {
		t.Errorf("a cursor past the end gave %v %q %v", page, next, err)
	}
	home.Unreachable = true
	_, storeErr := home.Store(ctx, hooks.HomeDocument{Set: "s", Name: "n"})
	_, _, listErr := home.List(ctx, "s", "")
	_, updateErr := home.Update(ctx, hooks.HomeDocument{Set: "s", Name: "n"}, "")
	for _, err := range []error{storeErr, listErr, updateErr} {
		if !errors.Is(err, hooks.ErrHomeUnreachable) {
			t.Errorf("an unreachable home gave %v", err)
		}
	}
}
