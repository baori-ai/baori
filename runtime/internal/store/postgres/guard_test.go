package postgres_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
)

// These run with no Postgres server, in npm test and before a push, so a schema change that would break the
// Postgres workflow is caught first.

func TestEveryTableIndexAndColumnThePostgresStepsMakeCanBeMadeAgain(t *testing.T) {
	for _, statement := range storetest.NotRerunnable(postgres.Steps()) {
		t.Errorf("a step fails when it runs again over a schema that holds it: %s", statement)
	}
}

func TestTheBehindTestsKnowHowToWindBackEveryPostgresSchemaVersionAndNoMore(t *testing.T) {
	current := len(postgres.Steps())
	for _, c := range []struct {
		version int
		known   bool
	}{{1, false}, {current + 1, false}} {
		if _, known := postgres.WindBack(c.version); known != c.known {
			t.Errorf("version %d has a wind back: %v, want %v", c.version, known, c.known)
		}
	}
	for version := 2; version <= current; version++ {
		if statements, known := postgres.WindBack(version); !known || len(statements) == 0 {
			t.Errorf("schema version %d has no wind back, so the Postgres behind tests cannot start below it; "+
				"add its case to WindBack", version)
		}
	}
}
