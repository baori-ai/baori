// Package picturetable is the Brain's picture in one SQL store, part of schema version 14: the things with their
// keys and links, the happenings with the things they touched, the happenings waiting to be filed, the count of
// happenings no agent handles and the flags for a person, each keyed by tenant first. This file holds the tables;
// the queries over them live beside it in files their owner keeps.
package picturetable

import (
	"context"
	"database/sql"
)

// Steps is the picture half of version 14, with the stuck index on (tenant, kind, since) for held things only.
func Steps(nanos string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS brain_things (tenant TEXT NOT NULL, id TEXT NOT NULL, grp TEXT NOT NULL,
			kind TEXT NOT NULL, state TEXT NOT NULL,
			holder_kind TEXT NOT NULL CHECK (holder_kind IN ('agent', 'person', 'nobody')), holder TEXT NOT NULL,
			since ` + nanos + ` NOT NULL, next TEXT NOT NULL, floor TEXT NOT NULL,
			data_class TEXT NOT NULL CHECK (data_class IN ('public', 'internal', 'personal', 'secret')),
			updated ` + nanos + ` NOT NULL, PRIMARY KEY (tenant, id))`,
		`CREATE INDEX IF NOT EXISTS brain_things_stuck ON brain_things (tenant, kind, since)
			WHERE holder_kind <> 'nobody'`,
		`CREATE TABLE IF NOT EXISTS brain_keys (tenant TEXT NOT NULL, tool TEXT NOT NULL, name TEXT NOT NULL,
			value TEXT NOT NULL, personal INTEGER NOT NULL, thing TEXT NOT NULL, UNIQUE (tenant, tool, name, value))`,
		`CREATE INDEX IF NOT EXISTS brain_keys_value ON brain_keys (tenant, name, value)`,
		`CREATE TABLE IF NOT EXISTS brain_links (tenant TEXT NOT NULL, from_thing TEXT NOT NULL, to_thing TEXT NOT NULL,
			rel TEXT NOT NULL CHECK (rel IN ('belongs-to', 'same-as')), flagged INTEGER NOT NULL,
			at ` + nanos + ` NOT NULL, UNIQUE (tenant, from_thing, to_thing, rel))`,
		`CREATE TABLE IF NOT EXISTS brain_happenings (tenant TEXT NOT NULL, id TEXT NOT NULL, tool TEXT NOT NULL,
			source_id TEXT NOT NULL, at ` + nanos + ` NOT NULL,
			from_kind TEXT NOT NULL CHECK (from_kind IN ('tool', 'agent', 'person')), from_name TEXT NOT NULL,
			what TEXT NOT NULL, handler TEXT, filed ` + nanos + ` NOT NULL, ord ` + nanos + ` NOT NULL,
			PRIMARY KEY (tenant, id), UNIQUE (tenant, tool, source_id))`,
		`CREATE INDEX IF NOT EXISTS brain_happenings_at ON brain_happenings (tenant, at, ord)`,
		`CREATE TABLE IF NOT EXISTS brain_touches (tenant TEXT NOT NULL, happening TEXT NOT NULL, thing TEXT NOT NULL,
			PRIMARY KEY (tenant, happening, thing))`,
		`CREATE TABLE IF NOT EXISTS brain_waiting (tenant TEXT NOT NULL, tool TEXT NOT NULL, source_id TEXT NOT NULL,
			body TEXT NOT NULL, queued ` + nanos + ` NOT NULL, attempts INTEGER NOT NULL, error TEXT,
			parked INTEGER NOT NULL, PRIMARY KEY (tenant, tool, source_id))`,
		`CREATE TABLE IF NOT EXISTS brain_unhandled (tenant TEXT NOT NULL, kind TEXT NOT NULL, what TEXT NOT NULL,
			count INTEGER NOT NULL, last ` + nanos + ` NOT NULL, PRIMARY KEY (tenant, kind, what))`,
		`CREATE TABLE IF NOT EXISTS brain_flags (tenant TEXT NOT NULL, thing TEXT NOT NULL,
			reason TEXT NOT NULL CHECK (reason IN ('stuck', 'join')), since_at ` + nanos + ` NOT NULL, other TEXT,
			at ` + nanos + ` NOT NULL, PRIMARY KEY (tenant, thing, reason, since_at))`,
	}
}

// Tables lists the tables this half of version 14 makes, children first, for the step down.
func Tables() []string {
	return []string{
		"brain_flags", "brain_unhandled", "brain_waiting", "brain_touches", "brain_happenings", "brain_links",
		"brain_keys", "brain_things",
	}
}

// Indexes lists the indexes this half of version 14 makes.
func Indexes() []string {
	return []string{"brain_things_stuck", "brain_keys_value", "brain_happenings_at"}
}

// Down takes the picture half of version 14 away: every index, then every table.
func Down() []string {
	down := []string{}
	for _, index := range Indexes() {
		down = append(down, `DROP INDEX IF EXISTS `+index)
	}
	for _, table := range Tables() {
		down = append(down, `DROP TABLE IF EXISTS `+table)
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
