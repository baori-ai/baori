// Package learntable is Momo's tables in one SQL store and the home of schema version 14 as one step: the lessons
// with one open proposal per fingerprint, the refused fingerprints, the kept and exposing cases, the tickets, the
// switches, the weekly numbers, the scan cursors and the corrections a person taught, each keyed by tenant first.
// Version 14 is these tables with the run tenant, the entry versions and the picture, added and taken away together,
// and its step down is refused while any of them holds a row. This file holds the tables; the queries over them live
// beside it in files their owners keep.
package learntable

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/picturetable"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runtenant"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/versiontable"
)

// ErrHoldsLearning marks a step down of version 14 refused because a version 14 table holds a row.
var ErrHoldsLearning = errors.New(
	"version 14 holds learned entries, lessons, tickets or happenings; nothing was dropped")

// OpenStates are the lesson states that hold a proposal open, one per fingerprint by learning_lessons_open.
func OpenStates() []string {
	return []string{"proposed", "waiting", "approved"}
}

// Steps is the learning half of version 14.
func Steps(nanos string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS learning_lessons (tenant TEXT NOT NULL, id TEXT NOT NULL, agent TEXT NOT NULL,
			agent_version TEXT NOT NULL, kind TEXT NOT NULL, path TEXT NOT NULL, text TEXT NOT NULL, target TEXT NOT NULL,
			evidence TEXT NOT NULL, expects TEXT NOT NULL, confidence REAL NOT NULL, fingerprint TEXT NOT NULL,
			state TEXT NOT NULL, approval TEXT, run TEXT, proof TEXT, taught_by TEXT, created ` + nanos + ` NOT NULL,
			updated ` + nanos + ` NOT NULL, PRIMARY KEY (tenant, id))`,
		`CREATE INDEX IF NOT EXISTS learning_lessons_agent ON learning_lessons (tenant, agent, state)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS learning_lessons_open ON learning_lessons (tenant, fingerprint)
			WHERE state IN ('proposed', 'waiting', 'approved')`,
		`CREATE TABLE IF NOT EXISTS learning_refused (tenant TEXT NOT NULL, fingerprint TEXT NOT NULL,
			lesson TEXT NOT NULL, agent TEXT NOT NULL, reason TEXT NOT NULL, at ` + nanos + ` NOT NULL,
			PRIMARY KEY (tenant, fingerprint, lesson))`,
		`CREATE TABLE IF NOT EXISTS learning_cases (tenant TEXT NOT NULL, agent TEXT NOT NULL, run TEXT NOT NULL,
			sort TEXT NOT NULL CHECK (sort IN ('kept', 'exposing')), lesson TEXT, input TEXT NOT NULL,
			answers TEXT NOT NULL, output TEXT NOT NULL, subject_kind TEXT, subject_digest TEXT,
			at ` + nanos + ` NOT NULL, PRIMARY KEY (tenant, agent, run, sort))`,
		`CREATE TABLE IF NOT EXISTS learning_tickets (tenant TEXT NOT NULL, lesson TEXT NOT NULL,
			connection TEXT NOT NULL, ticket_key TEXT, url TEXT,
			state TEXT NOT NULL CHECK (state IN ('pending', 'created', 'shipped')), attempts INTEGER NOT NULL,
			at ` + nanos + ` NOT NULL, shipped_at ` + nanos + `, PRIMARY KEY (tenant, lesson))`,
		`CREATE TABLE IF NOT EXISTS learning_switches (tenant TEXT NOT NULL, agent TEXT NOT NULL, on_ INTEGER NOT NULL,
			by_ TEXT NOT NULL, at ` + nanos + ` NOT NULL, PRIMARY KEY (tenant, agent))`,
		`CREATE TABLE IF NOT EXISTS learning_numbers (tenant TEXT NOT NULL, agent TEXT NOT NULL, week TEXT NOT NULL,
			runs INTEGER NOT NULL, succeeded INTEGER NOT NULL, cost_micros ` + nanos + ` NOT NULL,
			guard_passed INTEGER NOT NULL, signals TEXT NOT NULL, partial INTEGER NOT NULL,
			PRIMARY KEY (tenant, agent, week))`,
		`CREATE TABLE IF NOT EXISTS learning_cursors (tenant TEXT NOT NULL, agent TEXT NOT NULL, cursor TEXT NOT NULL,
			since ` + nanos + ` NOT NULL, PRIMARY KEY (tenant, agent))`,
		`CREATE TABLE IF NOT EXISTS learning_teach (tenant TEXT NOT NULL, id TEXT NOT NULL, agent TEXT NOT NULL,
			run TEXT NOT NULL, correction TEXT NOT NULL, taught_by TEXT NOT NULL, at ` + nanos + ` NOT NULL,
			used INTEGER NOT NULL, PRIMARY KEY (tenant, id))`,
	}
}

// Tables lists the tables the learning half makes.
func Tables() []string {
	return []string{
		"learning_lessons", "learning_refused", "learning_cases", "learning_tickets", "learning_switches",
		"learning_numbers", "learning_cursors", "learning_teach",
	}
}

// Down takes the learning half away: its indexes, then its tables.
func Down() []string {
	down := []string{`DROP INDEX IF EXISTS learning_lessons_open`, `DROP INDEX IF EXISTS learning_lessons_agent`}
	for _, table := range Tables() {
		down = append(down, `DROP TABLE IF EXISTS `+table)
	}
	return down
}

// Version14Steps is schema version 14 as one re-runnable step, the same on the embedded file and on Postgres, whose
// list the Data API store takes: the run tenant, the entry versions, the learning tables and the picture.
func Version14Steps(nanos string) []string {
	steps := append([]string{}, runtenant.Steps(nanos)...)
	steps = append(steps, versiontable.Steps(nanos)...)
	steps = append(steps, Steps(nanos)...)
	return append(steps, picturetable.Steps(nanos)...)
}

// Version14Down takes version 14 away, in the reverse order of its step.
func Version14Down() []string {
	down := append([]string{}, picturetable.Down()...)
	down = append(down, Down()...)
	down = append(down, versiontable.Down()...)
	return append(down, runtenant.Down()...)
}

// Version14Tables lists every table version 14 makes.
func Version14Tables() []string {
	tables := append([]string{}, versiontable.Tables()...)
	tables = append(tables, Tables()...)
	return append(tables, picturetable.Tables()...)
}

// RefuseDown refuses the step down of version 14 while any version 14 table holds a row, or a knowledge document
// carries a learned origin: dropping them would lose learned entries, lessons, tickets or happenings.
func RefuseDown(ctx context.Context, tx *sql.Tx, name string) error {
	counts := []string{`SELECT COUNT(*) FROM knowledge_documents WHERE origin IS NOT NULL`}
	for _, table := range Version14Tables() {
		counts = append(counts, `SELECT COUNT(*) FROM `+table)
	}
	for _, count := range counts {
		var held int
		if err := tx.QueryRowContext(ctx, count).Scan(&held); err != nil {
			return fmt.Errorf("reading the version 14 tables of %s: %w", name, err)
		}
		if held > 0 {
			return fmt.Errorf("the store %s: %w", name, ErrHoldsLearning)
		}
	}
	return nil
}

// Dialect is what the store the tables live in gives them.
type Dialect struct {
	DB *sql.DB
	// Tx runs one transaction; a durable one is on disk before it returns.
	Tx func(ctx context.Context, durable bool, fn func(*sql.Tx) error) error
	// Q rewrites the ? placeholders for the engine.
	Q func(query string) string
}
