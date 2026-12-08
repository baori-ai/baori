package main

import (
	"context"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/observe"
	"github.com/baori-ai/baori/runtime/internal/egret/road"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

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
		Removals: p.keeper.RemovalsPending, Tries: r.tries.Rows, CountsPath: env(countsSetting),
		Stages: func(context.Context) []egret.ObservedProgress {
			return r.progress.Blocks()
		},
		Refused: func(context.Context) *egret.ObservedC9Refused { return r.c9.Block() },
	}, statement: pipe.Observed}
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

// logf writes one connector line to the wiring's log, for the feeds that log through a format.
func (w wiring) logf(format string, args ...any) {
	_, _ = fmt.Fprintf(w.log, "connector: "+format+"\n", args...)
}

// refusedWith is the connector's Refused part: a refused sync reply is counted with the refusals and the trimmed C9.
func (r *roadParts) refusedWith(refusals *observe.Refusals) func(error) {
	return func(err error) {
		refusals.RefusedReply(err)
		r.c9.Reply(err)
	}
}
