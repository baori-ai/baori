package cryptowire

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// Targets reads the memories the sweep moves from the compiled plans: each memory step's memory and subject kind,
// in the one tenant.
func Targets(plans string) []rotation.Target {
	names, _ := filepath.Glob(filepath.Join(plans, "*.json"))
	sort.Strings(names)
	seen := map[rotation.Target]bool{}
	var out []rotation.Target
	for _, name := range names {
		body, err := os.ReadFile(name) //nolint:gosec // the guard's own compiled plans folder
		if err != nil {
			continue
		}
		var doc any
		if json.Unmarshal(body, &doc) != nil {
			continue
		}
		for _, t := range memoryTargets(doc) {
			if !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	return out
}

func memoryTargets(node any) []rotation.Target {
	var out []rotation.Target
	switch v := node.(type) {
	case map[string]any:
		kind, _ := v["kind"].(string)
		name, _ := v["memory"].(string)
		subject, _ := v["subjectKind"].(string)
		if kind == "memory" && name != "" && subject != "" {
			out = append(out, rotation.Target{Tenant: memory.DefaultTenant, Memory: name, Kind: subject})
		}
		for _, child := range v {
			out = append(out, memoryTargets(child)...)
		}
	case []any:
		for _, child := range v {
			out = append(out, memoryTargets(child)...)
		}
	}
	return out
}

// Rotate runs one round: add the keys that fell due, move sealed memory values to the newest memory key, and retire
// every older memory key no value names any more. With no memory key, or a sealer not yet on the key store, it only
// adds keys.
func (w *Wired) Rotate(ctx context.Context, d wire.Driver, targets []rotation.Target) error {
	if _, err := w.schedule.Tick(ctx); err != nil {
		return err
	}
	if !w.keyed || d == nil {
		return nil
	}
	current, err := w.Store.Current(ctx, keystore.PurposeMemorySeal, w.now())
	if errors.Is(err, cryptojob.ErrKeyNotFound) || (err == nil && len(current) == 0) {
		return nil
	}
	if err != nil {
		return err
	}
	sweep := &rotation.Sweep{Driver: d, Ring: w.MemoryRing(), Targets: targets, Now: w.now, Log: w.log}
	result, err := sweep.Run(ctx)
	if err != nil || !result.Done {
		return err
	}
	return w.retire(ctx, d, targets, current)
}

// retire marks each older, announced, unretired memory key retired once no value names it; a key still in use stays.
func (w *Wired) retire(ctx context.Context, d wire.Driver, targets []rotation.Target, current []keystore.Key) error {
	entries, err := w.Store.List(ctx, keystore.PurposeMemorySeal)
	if err != nil {
		return err
	}
	r := rotation.Retirement{Store: w.Store, Driver: d, Targets: targets, Now: w.now, Log: w.log}
	for _, e := range entries {
		if !older(e, current, w.now()) {
			continue
		}
		if err := r.Retire(ctx, e.ID); err != nil && !errors.Is(err, rotation.ErrInUse) {
			return err
		}
	}
	return nil
}

// older says a memory key is an announced, unretired key older than every current one: never a key the schedule
// added and has not announced yet, which no value names only because it is not in use yet.
func older(e keystore.Entry, current []keystore.Key, now time.Time) bool {
	if e.ValidTo != nil || e.AnnounceAt == nil || e.AnnounceAt.After(now) {
		return false
	}
	return !slices.ContainsFunc(current, func(k keystore.Key) bool {
		return k.ID == e.ID || !e.ValidFrom.Before(k.ValidFrom)
	})
}

// Run rotates every period until ctx ends, logging a failed round with its sentence, which names key ids only.
func (w *Wired) Run(ctx context.Context, d wire.Driver, targets []rotation.Target, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if err := w.Rotate(ctx, d, targets); err != nil && ctx.Err() == nil {
			w.log.Warn("the key change round did not finish; it runs again on the next round",
				slog.String("error", err.Error()))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
