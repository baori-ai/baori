package main

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/observe"
	"github.com/baori-ai/baori/runtime/internal/egret/road"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

func (u *waitingUploads) hold(up seams.DesiredUpload) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.held) >= maxWaiting {
		for digest := range u.held {
			delete(u.held, digest)
			break
		}
	}
	u.held[up.Desired.ReleaseDigest] = up
}

func (u *waitingUploads) get(digest string) (seams.DesiredUpload, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	up, ok := u.held[digest]
	return up, ok
}

func (u *waitingUploads) take(digest string) (seams.DesiredUpload, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	up, ok := u.held[digest]
	delete(u.held, digest)
	return up, ok
}

// approvedReleases are the releases a rollback may name: the uploads this server ran live and keeps, newest first.
type approvedReleases struct {
	pipe *apply.Pipeline
}

func (a approvedReleases) Last(ctx context.Context, environment string, n int) ([]seams.ApprovedRelease, error) {
	return a.pipe.Last(ctx, environment, n)
}

// feedingPeople is the people store of the road: each document stored writes the guard's policy feed again, since
// the feed carries the people documents the policy in force names.
type feedingPeople struct {
	road.PeopleFiles
	feed *feedWriter
}

func (f *feedingPeople) Put(ctx context.Context, doc seams.PeopleDocument) error {
	if err := f.PeopleFiles.Put(ctx, doc); err != nil {
		return err
	}
	f.feed.write()
	return nil
}

// roadSources are the observed-state blocks of the runtime road, with the Egret statement read from the state.
type roadSources struct {
	observe.Road
	statement func() *egret.ObservedStatement
}

// Statement is the last Egret statement the apply pipeline recorded.
func (r roadSources) Statement(context.Context) *egret.ObservedStatement {
	return r.statement()
}

// sourcesOf binds the road's observed-state blocks.
func (r *roadParts) sourcesOf(env func(string) string, p chainParts, pipe *apply.Pipeline) roadSources {
	return roadSources{Road: observe.Road{
		Policy: func(context.Context) (contract.TrustPolicy, bool) {
			current, found, err := p.current()
			return current.Policy, err == nil && found
		},
		Removals: p.keeper.RemovalsPending, Tries: r.tries.Rows, Marks: r.marks, Environments: environmentsOf(p),
		CountsPath: env(countsSetting), Stages: func(context.Context) []egret.ObservedProgress {
			return r.progress.Blocks()
		},
		Refused: func(context.Context) *egret.ObservedC9Refused { return r.c9.Block() },
	}, statement: pipe.Observed}
}

// environmentsOf lists the environments of the policy in force, whose AI mark observed state carries.
func environmentsOf(p chainParts) func(context.Context) []string {
	return func(context.Context) []string {
		current, found, err := p.current()
		if err != nil || !found {
			return nil
		}
		names := make([]string, 0, len(current.Policy.Environments))
		for name := range current.Policy.Environments {
			names = append(names, name)
		}
		slices.Sort(names)
		return names
	}
}

// settle makes final every team-of-two removal past its 72 hours, each minute, until the wiring's context ends.
func (w wiring) settle(p chainParts) {
	tick := func() {
		ctx := w.context()
		for {
			if err := p.keeper.Settle(); err != nil {
				_, _ = fmt.Fprintln(w.log, "connector: settling removals:", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(settleEvery):
			}
		}
	}
	if w.sweeps == nil {
		go tick()
		return
	}
	w.sweeps.Go(tick)
}
