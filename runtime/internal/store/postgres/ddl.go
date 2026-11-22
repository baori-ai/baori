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

// steps is the Postgres schema, one list of statements per version, the same tables as the embedded file.
func steps() [][]string {
	return [][]string{
		runSteps(), sqlstore.MemorySteps("BIGINT"), knowledgeSteps(), sqlstore.BucketSteps("BIGINT"),
		tokens.Steps("BIGINT"), runsearch.Steps("BIGINT", "DOUBLE PRECISION"), sqlstore.ReReadSteps(),
		spendtable.Steps("BIGINT"), claimtable.Steps("BIGINT"), controltable.Steps("BIGINT", "BIGSERIAL PRIMARY KEY"),
		desktable.Steps("BIGINT"), looptable.Steps("BIGINT"), consoletable.Steps("BIGINT"),
		learntable.Version14Steps("BIGINT"),
	}
}

// runSteps is version 1: runs, steps, events, operations, approvals and the tables beside them.
func runSteps() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS runs (ord BIGSERIAL PRIMARY KEY, id TEXT NOT NULL UNIQUE, status TEXT NOT NULL,
			created BIGINT NOT NULL, doc TEXT NOT NULL, plan TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS runs_status ON runs (status, ord)`,
		`CREATE INDEX IF NOT EXISTS runs_created ON runs (created)`,
		`CREATE TABLE IF NOT EXISTS steps (ord BIGSERIAL PRIMARY KEY, run_id TEXT NOT NULL, path TEXT NOT NULL,
			doc TEXT NOT NULL, UNIQUE (run_id, path))`,
		`CREATE TABLE IF NOT EXISTS events (run_id TEXT NOT NULL, seq BIGINT NOT NULL, doc TEXT NOT NULL,
			PRIMARY KEY (run_id, seq))`,
		`CREATE TABLE IF NOT EXISTS operations (ord BIGSERIAL PRIMARY KEY, id TEXT NOT NULL UNIQUE, run_id TEXT NOT NULL,
			status TEXT NOT NULL, doc TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS operations_run ON operations (run_id, status)`,
		`CREATE TABLE IF NOT EXISTS claims (claim TEXT PRIMARY KEY, op_id TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS approvals (ord BIGSERIAL PRIMARY KEY, id TEXT NOT NULL UNIQUE, run_id TEXT NOT NULL,
			status TEXT NOT NULL, expires BIGINT NOT NULL, doc TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS approvals_status ON approvals (status, ord)`,
		`CREATE TABLE IF NOT EXISTS outbox (ord BIGSERIAL PRIMARY KEY, doc TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS repeats (ord BIGSERIAL PRIMARY KEY, scope TEXT NOT NULL, rkey TEXT NOT NULL,
			digest TEXT NOT NULL, run_id TEXT NOT NULL, expires BIGINT NOT NULL, UNIQUE (scope, rkey))`,
		`CREATE INDEX IF NOT EXISTS repeats_expires ON repeats (expires)`,
		`CREATE TABLE IF NOT EXISTS cards (ord BIGSERIAL PRIMARY KEY, approval_id TEXT NOT NULL, connection TEXT NOT NULL,
			revision INTEGER NOT NULL, doc TEXT NOT NULL, UNIQUE (approval_id, connection, revision))`,
		`CREATE TABLE IF NOT EXISTS subjects (subject TEXT NOT NULL, run_id TEXT NOT NULL, PRIMARY KEY (subject, run_id))`,
	}
}

// knowledgeSteps is version 3: knowledge documents, passages, sync positions and pinned embedding models.
func knowledgeSteps() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS knowledge_documents (id BIGSERIAL PRIMARY KEY, tenant TEXT NOT NULL, kset TEXT NOT NULL,
			source TEXT NOT NULL, document TEXT NOT NULL, version TEXT NOT NULL, kind TEXT NOT NULL,
			digest TEXT NOT NULL, UNIQUE (tenant, kset, source, document))`,
		`CREATE INDEX IF NOT EXISTS knowledge_documents_subject ON knowledge_documents (tenant, kind, digest)`,
		`CREATE TABLE IF NOT EXISTS knowledge_passages (id BIGSERIAL PRIMARY KEY,
			document_id BIGINT NOT NULL REFERENCES knowledge_documents (id) ON DELETE CASCADE,
			tenant TEXT NOT NULL, kset TEXT NOT NULL, ord INTEGER NOT NULL, words TEXT NOT NULL, body TEXT NOT NULL,
			words_tsv TSVECTOR GENERATED ALWAYS AS (to_tsvector('simple', words)) STORED,
			UNIQUE (document_id, ord))`,
		`CREATE INDEX IF NOT EXISTS knowledge_passages_set ON knowledge_passages (tenant, kset)`,
		`CREATE INDEX IF NOT EXISTS knowledge_passages_words ON knowledge_passages USING GIN (words_tsv)`,
		`CREATE TABLE IF NOT EXISTS knowledge_sync (tenant TEXT NOT NULL, kset TEXT NOT NULL, source TEXT NOT NULL,
			position TEXT NOT NULL, synced BIGINT NOT NULL, PRIMARY KEY (tenant, kset, source))`,
		`CREATE TABLE IF NOT EXISTS knowledge_sets (tenant TEXT NOT NULL, kset TEXT NOT NULL, model TEXT NOT NULL,
			dimensions INTEGER NOT NULL, PRIMARY KEY (tenant, kset))`,
	}
}
