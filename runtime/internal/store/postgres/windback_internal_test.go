package postgres

import (
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/claimtable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/consoletable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/controltable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/desktable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/looptable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runsearch"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/spendtable"
	"github.com/baori-ai/baori/runtime/internal/store/tokens"
)

// WindBack gives the statements that take one schema version away again on Postgres, so a test can put a store back
// at an older schema whatever version this guard is at. Version 1 is the base and has none. A version this guard
// does not know has none either, so a test that winds back from a newer one fails until its case is added here.
func WindBack(version int) ([]string, bool) {
	ways := map[int][]string{
		2: {`DROP TABLE memory_records`},
		3: {
			`DROP TABLE IF EXISTS knowledge_vectors`, `DROP TABLE knowledge_passages`, `DROP TABLE knowledge_documents`,
			`DROP TABLE knowledge_sync`, `DROP TABLE knowledge_sets`,
		},
		4: {`DROP TABLE buckets`}, 5: tokens.Down(), 6: runsearch.Down(), 7: sqlstore.ReReadDown(),
		8: spendtable.Down(), 9: claimtable.Down(), 10: controltable.Down(), 11: desktable.Down(),
		12: looptable.Down(), 13: consoletable.Down(), 14: learntable.Version14Down(),
	}
	way, known := ways[version]
	return way, known
}

// Steps is the Postgres schema, one list of statements per version.
func Steps() [][]string {
	return steps()
}
