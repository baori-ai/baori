package embedded

// steps is the embedded schema, one list of statements per version.
func steps() [][]string {
	return [][]string{
		{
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
		},
		{
			`CREATE TABLE memory_records (tenant TEXT NOT NULL, memory TEXT NOT NULL, kind TEXT NOT NULL,
				digest TEXT NOT NULL, version INTEGER NOT NULL, expires INTEGER, body TEXT NOT NULL,
				PRIMARY KEY (tenant, memory, kind, digest))`,
			`CREATE INDEX memory_records_expires ON memory_records (tenant, expires)`,
		},
	}
}
