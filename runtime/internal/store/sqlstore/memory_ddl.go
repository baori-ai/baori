package sqlstore

// MemorySteps is version 2 of every SQL store: the memory records, their expiry held in the dialect's integer type
// for epoch nanoseconds.
func MemorySteps(nanos string) []string {
	return []string{
		`CREATE TABLE memory_records (tenant TEXT NOT NULL, memory TEXT NOT NULL, kind TEXT NOT NULL,
			digest TEXT NOT NULL, version INTEGER NOT NULL, expires ` + nanos + `, body TEXT NOT NULL,
			PRIMARY KEY (tenant, memory, kind, digest))`,
		`CREATE INDEX memory_records_expires ON memory_records (tenant, expires)`,
	}
}
