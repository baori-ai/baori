package postgres

import (
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/claimtable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/controltable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runsearch"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/spendtable"
	"github.com/baori-ai/baori/runtime/internal/store/tokens"
)

// WindBack gives the statements that take one schema version away again on Postgres, so a test can put a store back
// at an older schema whatever version this guard is at. Version 1 is the base and has none. A version this guard
// does not know has none either, so a test that winds back from a newer one fails until its case is added here.
func WindBack(version int) ([]string, bool) {
	switch version {
	case 2:
		return []string{`DROP TABLE memory_records`}, true
	case 3:
		return []string{
			`DROP TABLE IF EXISTS knowledge_vectors`, `DROP TABLE knowledge_passages`, `DROP TABLE knowledge_documents`,
			`DROP TABLE knowledge_sync`, `DROP TABLE knowledge_sets`,
		}, true
	case 4:
		return []string{`DROP TABLE buckets`}, true
	case 5:
		return tokens.Down(), true
	case 6:
		return runsearch.Down(), true
	case 7:
		return sqlstore.ReReadDown(), true
	case 8:
		return spendtable.Down(), true
	case 9:
		return claimtable.Down(), true
	case 10:
		return controltable.Down(), true
	}
	return nil, false
}

// Steps is the Postgres schema, one list of statements per version.
func Steps() [][]string {
	return steps()
}
