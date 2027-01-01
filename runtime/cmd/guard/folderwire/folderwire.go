// Package folderwire gives a guard on Lambda the days its location gate set for run folders: the gate's event sets the
// number in the guard's own store, and the daily sweep, the only thing that deletes, keeps each folder that long.
package folderwire

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"

	"github.com/baori-ai/baori/runtime/cmd/guard/keyedwire"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/runfolder/retention"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/foldertable"
)

// Parts is a SQL store that gives the parts a table of its own is built on.
type Parts interface {
	TableParts() (*sql.DB, func(context.Context, bool, func(*sql.Tx) error) error, func(string) string)
}

func tableOf(parts Parts) *foldertable.Table {
	db, _, q := parts.TableParts()
	return foldertable.New(db, q)
}

// Least is how many days the sweep keeps every run folder at the least. A guard that is no Lambda function, or keeps no
// SQL store, has none, as no location gate reaches it.
func Least(env func(string) string, kept any) func(context.Context) (int, error) {
	parts, ok := kept.(Parts)
	if !ok || env(keyedwire.FunctionNameKey) == "" {
		return nil
	}
	return tableOf(parts).Load
}

// Set does the gate's lifecycle.set on the guard's own store: a person sets the days, and Egret only raises them. The
// answer says the days set now, which are not those Egret asked for when it asked for less, and the days in force: a
// plan of the folder that keeps its runs longer still counts.
func Set(ctx context.Context, parts Parts, plans string, event gateevent.Event) (gateevent.Answer, error) {
	table := tableOf(parts)
	before, err := table.Load(ctx)
	if err != nil {
		return gateevent.Answer{}, err
	}
	keep := table.Raise
	if event.Signer == gateevent.SignerPerson {
		keep = table.Set
	}
	if err := keep(ctx, event.Days); err != nil {
		return gateevent.Answer{}, err
	}
	days, err := table.Load(ctx)
	return gateevent.Answer{
		Control: event.Control, Already: before == event.Days, Days: days, DaysInForce: max(days, longest(plans)),
	}, err
}

// longest is the most days a signed plan of the folder keeps its run folders.
func longest(plans string) int {
	files, _ := filepath.Glob(filepath.Join(plans, "*.json"))
	days := 0
	for _, file := range files {
		if raw, err := os.ReadFile(filepath.Clean(file)); err == nil {
			days = max(days, retention.DaysOf(raw))
		}
	}
	return days
}
