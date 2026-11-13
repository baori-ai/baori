package embedded

// steps is the embedded schema, one list of statements per version.
func steps() [][]string {
	return [][]string{runSteps(), memorySteps(), knowledgeSteps()}
}

// runSteps is version 1: runs, steps, events, operations, approvals and the tables beside them.
func runSteps() []string {
	return []string{
		`CREATE TABLE runs (ord INTEGER PRIMARY KEY, id TEXT NOT NULL UNIQUE, status TEXT NOT NULL,
			created INTEGER NOT NULL, doc TEXT NOT NULL, plan TEXT NOT NULL)`,
		`CREATE INDEX runs_status ON runs (status, ord)`,
		`CREATE INDEX runs_created ON runs (created)`,
		`CREATE TABLE steps (ord INTEGER PRIMARY KEY, run_id TEXT NOT NULL, path TEXT NOT NULL, doc TEXT NOT NULL,
			UNIQUE (run_id, path))`,
		`CREATE TABLE events (run_id TEXT NOT NULL, seq INTEGER NOT NULL, doc TEXT NOT NULL, PRIMARY KEY (run_id, seq))`,
		`CREATE TABLE operations (ord INTEGER PRIMARY KEY, id TEXT NOT NULL UNIQUE, run_id TEXT NOT NULL,
			status TEXT NOT NULL, doc TEXT NOT NULL)`,
		`CREATE INDEX operations_run ON operations (run_id, status)`,
		`CREATE TABLE claims (claim TEXT PRIMARY KEY, op_id TEXT NOT NULL)`,
		`CREATE TABLE approvals (ord INTEGER PRIMARY KEY, id TEXT NOT NULL UNIQUE, run_id TEXT NOT NULL,
			status TEXT NOT NULL, expires INTEGER NOT NULL, doc TEXT NOT NULL)`,
		`CREATE INDEX approvals_status ON approvals (status, ord)`,
		`CREATE TABLE outbox (ord INTEGER PRIMARY KEY, doc TEXT NOT NULL)`,
		`CREATE TABLE repeats (ord INTEGER PRIMARY KEY, scope TEXT NOT NULL, rkey TEXT NOT NULL, digest TEXT NOT NULL,
			run_id TEXT NOT NULL, expires INTEGER NOT NULL, UNIQUE (scope, rkey))`,
		`CREATE INDEX repeats_expires ON repeats (expires)`,
		`CREATE TABLE cards (ord INTEGER PRIMARY KEY, approval_id TEXT NOT NULL, connection TEXT NOT NULL,
			revision INTEGER NOT NULL, doc TEXT NOT NULL, UNIQUE (approval_id, connection, revision))`,
		`CREATE TABLE subjects (subject TEXT NOT NULL, run_id TEXT NOT NULL, PRIMARY KEY (subject, run_id))`,
	}
}

// memorySteps is version 2: the memory records.
func memorySteps() []string {
	return []string{
		`CREATE TABLE memory_records (tenant TEXT NOT NULL, memory TEXT NOT NULL, kind TEXT NOT NULL,
			digest TEXT NOT NULL, version INTEGER NOT NULL, expires INTEGER, body TEXT NOT NULL,
			PRIMARY KEY (tenant, memory, kind, digest))`,
		`CREATE INDEX memory_records_expires ON memory_records (tenant, expires)`,
	}
}

// knowledgeSteps is version 3: knowledge documents, passages, sync positions and pinned embedding models.
func knowledgeSteps() []string {
	return []string{
		`CREATE TABLE knowledge_documents (id INTEGER PRIMARY KEY, tenant TEXT NOT NULL, kset TEXT NOT NULL,
			source TEXT NOT NULL, document TEXT NOT NULL, version TEXT NOT NULL, kind TEXT NOT NULL,
			digest TEXT NOT NULL, UNIQUE (tenant, kset, source, document))`,
		`CREATE INDEX knowledge_documents_subject ON knowledge_documents (tenant, kind, digest)`,
		`CREATE TABLE knowledge_passages (id INTEGER PRIMARY KEY,
			document_id INTEGER NOT NULL REFERENCES knowledge_documents (id) ON DELETE CASCADE,
			tenant TEXT NOT NULL, kset TEXT NOT NULL, ord INTEGER NOT NULL, words TEXT NOT NULL, body TEXT NOT NULL,
			UNIQUE (document_id, ord))`,
		`CREATE INDEX knowledge_passages_set ON knowledge_passages (tenant, kset)`,
		`CREATE VIRTUAL TABLE knowledge_words USING fts5(words, content='knowledge_passages', content_rowid='id')`,
		`CREATE TRIGGER knowledge_words_in AFTER INSERT ON knowledge_passages BEGIN
			INSERT INTO knowledge_words (rowid, words) VALUES (new.id, new.words); END`,
		`CREATE TRIGGER knowledge_words_out AFTER DELETE ON knowledge_passages BEGIN
			INSERT INTO knowledge_words (knowledge_words, rowid, words) VALUES ('delete', old.id, old.words); END`,
		`CREATE TABLE knowledge_sync (tenant TEXT NOT NULL, kset TEXT NOT NULL, source TEXT NOT NULL,
			position TEXT NOT NULL, synced INTEGER NOT NULL, PRIMARY KEY (tenant, kset, source))`,
		`CREATE TABLE knowledge_sets (tenant TEXT NOT NULL, kset TEXT NOT NULL, model TEXT NOT NULL,
			dimensions INTEGER NOT NULL, PRIMARY KEY (tenant, kset))`,
	}
}
