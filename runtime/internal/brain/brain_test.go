package brain_test

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
)

// @obligation AC-6
// TestEightGroupsAndAStuckAgePerKind holds the eight groups and the stuck age of a kind, seven days by default.
func TestEightGroupsAndAStuckAgePerKind(t *testing.T) {
	if groups := brain.Groups(); len(groups) != 8 || groups[0] != brain.GroupMarket || groups[7] != brain.GroupRules {
		t.Errorf("the groups are %v", groups)
	}
	s := brain.Settings{Kinds: map[string]brain.KindSettings{"invoice": {StuckDays: 3}}}
	if s.StuckAfter("invoice") != 72*time.Hour || s.StuckAfter("signup") != brain.DefaultStuckDays*24*time.Hour {
		t.Error("the stuck ages are wrong")
	}
	if brain.IntakeTake != 5000 || brain.IntakePage != 500 {
		t.Error("the intake take and page moved")
	}
}
