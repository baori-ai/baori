package postgres

// steps is the Postgres schema, one list of statements per version, the same tables as the embedded file.
func steps() [][]string {
	return [][]string{
		{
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
		},
		{
			`CREATE TABLE memory_records (tenant TEXT NOT NULL, memory TEXT NOT NULL, kind TEXT NOT NULL,
				digest TEXT NOT NULL, version INTEGER NOT NULL, expires BIGINT, body TEXT NOT NULL,
				PRIMARY KEY (tenant, memory, kind, digest))`,
			`CREATE INDEX memory_records_expires ON memory_records (tenant, expires)`,
		},
	}
}
