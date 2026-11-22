package versiontable_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/versiontable"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
)

// @obligation AC-1
// TestTheEntryVersionsHalfOfVersion14RerunsAndHasAWayDown holds every statement re-runnable on both engines and gives a
// way down for each; the migration itself is proven on both stores by learntable's version 14 tests.
func TestTheEntryVersionsHalfOfVersion14RerunsAndHasAWayDown(t *testing.T) {
	for _, nanos := range []string{"INTEGER", "BIGINT"} {
		steps := versiontable.Steps(nanos)
		if len(steps) == 0 || len(storetest.NotRerunnable([][]string{steps})) != 0 {
			t.Errorf("the %s steps %v are empty or not re-runnable", nanos, steps)
		}
	}
	for _, statement := range versiontable.Down() {
		if !strings.HasPrefix(statement, "DROP ") && !strings.Contains(statement, " DROP COLUMN ") {
			t.Errorf("the way down %q drops nothing", statement)
		}
	}
}

func TestTheLearnedColumnsAreNullable(t *testing.T) {
	steps := versiontable.Steps("BIGINT")
	for i, column := range versiontable.LearnedColumns() {
		added := steps[2+i]
		if !strings.Contains(added, "ADD COLUMN IF NOT EXISTS "+column+" ") || strings.Contains(added, "NOT NULL") {
			t.Errorf("the learned column %s is not added nullable: %s", column, added)
		}
	}
	if len(versiontable.Tables()) != 1 {
		t.Errorf("tables %v", versiontable.Tables())
	}
}
