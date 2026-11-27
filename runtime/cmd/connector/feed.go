package main

import (
	"context"
	"log/slog"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
	"github.com/baori-ai/baori/runtime/internal/egret/policyfeed"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// feedWriter writes the guard's policy feed (HT-6): the signed trust policy in force and the signed people document
// each environment's reach names, when the server holds it, written whole at mode 0600 on the volume the guard
// reads. It is written at start, after each policy put in force and after each people document stored; the feed
// sequence rises with every write, so the guard refuses an older one. With no path set, nothing is written.
type feedWriter struct {
	path     string
	policies *policy.Store
	people   seams.PeopleStore
	now      seams.Now
	mu       sync.Mutex
}

// write writes the feed for the policy in force. A server with no policy writes none; a failure is logged, as the
// guard then keeps reading the feed it held, which fails closed.
func (f *feedWriter) write() {
	if f == nil || f.path == "" {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	current, found, err := f.policies.Current()
	if err != nil || !found {
		return
	}
	feed, err := f.feedOf(current)
	if err == nil {
		err = policyfeed.Write(f.path, feed)
	}
	if err != nil {
		slog.Error("the connector could not write the guard's policy feed; the guard keeps the feed it holds",
			"path", f.path, "error", err)
		return
	}
	slog.Info("the connector wrote the guard's policy feed", "policy_digest", feed.PolicyDigest,
		"feed_sequence", feed.FeedSequence)
}

// feedOf is the feed of a policy: its bundle and the people documents of its environments the server holds.
func (f *feedWriter) feedOf(current chain.Signed) (policyfeed.Feed, error) {
	parsed, err := policy.New()
	if err != nil {
		return policyfeed.Feed{}, err
	}
	trust, err := parsed.Parse(current.Payload)
	if err != nil {
		return policyfeed.Feed{}, err
	}
	sequence := int64(1)
	if held, err := policyfeed.Read(f.path); err == nil {
		sequence = held.FeedSequence + 1
	}
	people := map[string][]byte{}
	for environment, value := range trust.Environments {
		doc, err := f.people.Get(context.Background(), string(value.Reach.PeopleDocument))
		if err == nil && doc.Environment == environment {
			people[environment] = doc.Bundle
		}
	}
	return policyfeed.Feed{
		Version: policyfeed.Version, PolicyDigest: current.Digest, PolicySequence: trust.Sequence,
		FeedSequence: sequence, WrittenAt: f.now().UTC(), PolicyBundle: current.Bundle, People: people,
	}, nil
}
