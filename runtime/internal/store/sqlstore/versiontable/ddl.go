// Package versiontable is the entry versions of one SQL store, part of schema version 14: every learned or person
// write of a memory or knowledge entry kept as a version with its provenance, and the learned columns of the
// knowledge documents, where a NULL state reads as approved so every document kept before version 14 stays readable.
// This file holds the tables; the queries over them live beside it in files their owner keeps.
package versiontable

import (
	"context"
	"database/sql"
)

// LearnedColumns are the nullable columns version 14 adds to knowledge_documents, in the order the step adds them.
func LearnedColumns() []string {
	return []string{"origin", "state", "lesson", "approved_by", "evidence", "entry_version"}
}

// Steps is the versions half of version 14: entry_versions keyed by tenant first with its subject index, and the
// learned columns of the knowledge documents, each added only when it is missing.
func Steps(nanos string) []string {
	steps := []string{
		`CREATE TABLE IF NOT EXISTS entry_versions (tenant TEXT NOT NULL,
			family TEXT NOT NULL CHECK (family IN ('memory', 'knowledge')), set_name TEXT NOT NULL, entry TEXT NOT NULL,
			version INTEGER NOT NULL, body TEXT NOT NULL, origin TEXT NOT NULL, state TEXT NOT NULL, lesson TEXT,
			evidence TEXT, approved_by TEXT, written_by TEXT, run TEXT, subject_kind TEXT, subject_digest TEXT,
			undo_of INTEGER, at ` + nanos + ` NOT NULL, PRIMARY KEY (tenant, family, set_name, entry, version))`,
		`CREATE INDEX IF NOT EXISTS entry_versions_subject ON entry_versions (tenant, subject_kind, subject_digest)`,
	}
	for _, column := range LearnedColumns() {
		kind := "TEXT"
		if column == "entry_version" {
			kind = "INTEGER"
		}
		steps = append(steps, `ALTER TABLE knowledge_documents ADD COLUMN IF NOT EXISTS `+column+` `+kind)
	}
	return steps
}

// Tables lists the tables this half of version 14 makes, for the step down's refusal.
func Tables() []string {
	return []string{"entry_versions"}
}

// Down takes the versions half of version 14 away: the table, its index and the learned columns.
func Down() []string {
	down := []string{`DROP INDEX IF EXISTS entry_versions_subject`, `DROP TABLE IF EXISTS entry_versions`}
	for _, column := range LearnedColumns() {
		down = append(down, `ALTER TABLE knowledge_documents DROP COLUMN `+column)
	}
	return down
}

// Dialect is what the store the tables live in gives them.
type Dialect struct {
	DB *sql.DB
	// Tx runs one transaction; a durable one is on disk before it returns.
	Tx func(ctx context.Context, durable bool, fn func(*sql.Tx) error) error
	// Q rewrites the ? placeholders for the engine.
	Q func(query string) string
}
