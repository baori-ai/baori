package picturetable_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/picturetable"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
)

// @obligation AC-1
// TestThePictureHalfOfVersion14RerunsAndHasAWayDown holds every statement re-runnable on both engines and gives a
// way down for each; the migration itself is proven on both stores by learntable's version 14 tests.
func TestThePictureHalfOfVersion14RerunsAndHasAWayDown(t *testing.T) {
	for _, nanos := range []string{"INTEGER", "BIGINT"} {
		steps := picturetable.Steps(nanos)
		if len(steps) == 0 || len(storetest.NotRerunnable([][]string{steps})) != 0 {
			t.Errorf("the %s steps %v are empty or not re-runnable", nanos, steps)
		}
	}
	for _, statement := range picturetable.Down() {
		if !strings.HasPrefix(statement, "DROP ") && !strings.Contains(statement, " DROP COLUMN ") {
			t.Errorf("the way down %q drops nothing", statement)
		}
	}
}

func TestTheStuckIndexCoversHeldThingsOnly(t *testing.T) {
	steps := strings.Join(picturetable.Steps("BIGINT"), "\n")
	if !strings.Contains(steps, "brain_things_stuck ON brain_things (tenant, kind, since)") ||
		!strings.Contains(steps, "WHERE holder_kind <> 'nobody'") || len(picturetable.Indexes()) != 3 {
		t.Error("the stuck index is not on (tenant, kind, since) for held things")
	}
}
