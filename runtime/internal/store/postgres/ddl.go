package postgres

// steps is the Postgres schema, one list of statements per version, the same tables as the embedded file.
func steps() [][]string {
	return [][]string{runSteps(), memorySteps(), knowledgeSteps()}
}

// runSteps is version 1: runs, steps, events, operations, approvals and the tables beside them.
func runSteps() []string {
	return []string{
		`CREATE TABLE runs (ord BIGSERIAL PRIMARY KEY, id TEXT NOT NULL UNIQUE, status TEXT NOT NULL,
			created BIGINT NOT NULL, doc TEXT NOT NULL, plan TEXT NOT NULL)`,
		`CREATE INDEX runs_status ON runs (status, ord)`,
		`CREATE INDEX runs_created ON runs (created)`,
		`CREATE TABLE steps (ord BIGSERIAL PRIMARY KEY, run_id TEXT NOT NULL, path TEXT NOT NULL, doc TEXT NOT NULL,
			UNIQUE (run_id, path))`,
		`CREATE TABLE events (run_id TEXT NOT NULL, seq BIGINT NOT NULL, doc TEXT NOT NULL, PRIMARY KEY (run_id, seq))`,
		`CREATE TABLE operations (ord BIGSERIAL PRIMARY KEY, id TEXT NOT NULL UNIQUE, run_id TEXT NOT NULL,
			status TEXT NOT NULL, doc TEXT NOT NULL)`,
		`CREATE INDEX operations_run ON operations (run_id, status)`,
		`CREATE TABLE claims (claim TEXT PRIMARY KEY, op_id TEXT NOT NULL)`,
		`CREATE TABLE approvals (ord BIGSERIAL PRIMARY KEY, id TEXT NOT NULL UNIQUE, run_id TEXT NOT NULL,
			status TEXT NOT NULL, expires BIGINT NOT NULL, doc TEXT NOT NULL)`,
		`CREATE INDEX approvals_status ON approvals (status, ord)`,
		`CREATE TABLE outbox (ord BIGSERIAL PRIMARY KEY, doc TEXT NOT NULL)`,
		`CREATE TABLE repeats (ord BIGSERIAL PRIMARY KEY, scope TEXT NOT NULL, rkey TEXT NOT NULL, digest TEXT NOT NULL,
			run_id TEXT NOT NULL, expires BIGINT NOT NULL, UNIQUE (scope, rkey))`,
		`CREATE INDEX repeats_expires ON repeats (expires)`,
		`CREATE TABLE cards (ord BIGSERIAL PRIMARY KEY, approval_id TEXT NOT NULL, connection TEXT NOT NULL,
			revision INTEGER NOT NULL, doc TEXT NOT NULL, UNIQUE (approval_id, connection, revision))`,
		`CREATE TABLE subjects (subject TEXT NOT NULL, run_id TEXT NOT NULL, PRIMARY KEY (subject, run_id))`,
	}
}

// memorySteps is version 2: the memory records.
func memorySteps() []string {
	return []string{
		`CREATE TABLE memory_records (tenant TEXT NOT NULL, memory TEXT NOT NULL, kind TEXT NOT NULL,
			digest TEXT NOT NULL, version INTEGER NOT NULL, expires BIGINT, body TEXT NOT NULL,
			PRIMARY KEY (tenant, memory, kind, digest))`,
		`CREATE INDEX memory_records_expires ON memory_records (tenant, expires)`,
	}
}

// knowledgeSteps is version 3: knowledge documents, passages, sync positions and pinned embedding models.
func knowledgeSteps() []string {
	return []string{
		`CREATE TABLE knowledge_documents (id BIGSERIAL PRIMARY KEY, tenant TEXT NOT NULL, kset TEXT NOT NULL,
			source TEXT NOT NULL, document TEXT NOT NULL, version TEXT NOT NULL, kind TEXT NOT NULL,
			digest TEXT NOT NULL, UNIQUE (tenant, kset, source, document))`,
		`CREATE INDEX knowledge_documents_subject ON knowledge_documents (tenant, kind, digest)`,
		`CREATE TABLE knowledge_passages (id BIGSERIAL PRIMARY KEY,
			document_id BIGINT NOT NULL REFERENCES knowledge_documents (id) ON DELETE CASCADE,
			tenant TEXT NOT NULL, kset TEXT NOT NULL, ord INTEGER NOT NULL, words TEXT NOT NULL, body TEXT NOT NULL,
			words_tsv TSVECTOR GENERATED ALWAYS AS (to_tsvector('simple', words)) STORED,
			UNIQUE (document_id, ord))`,
		`CREATE INDEX knowledge_passages_set ON knowledge_passages (tenant, kset)`,
		`CREATE INDEX knowledge_passages_words ON knowledge_passages USING GIN (words_tsv)`,
		`CREATE TABLE knowledge_sync (tenant TEXT NOT NULL, kset TEXT NOT NULL, source TEXT NOT NULL,
			position TEXT NOT NULL, synced BIGINT NOT NULL, PRIMARY KEY (tenant, kset, source))`,
		`CREATE TABLE knowledge_sets (tenant TEXT NOT NULL, kset TEXT NOT NULL, model TEXT NOT NULL,
			dimensions INTEGER NOT NULL, PRIMARY KEY (tenant, kset))`,
	}
}
