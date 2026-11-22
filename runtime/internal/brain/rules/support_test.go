package rules_test

import (
	"context"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/braintest"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/picturetable"
)

const (
	tenant     = "acme"
	toolStripe = "stripe"
	kindSignup = "signup"
	onboarding = "onboarding"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = at
}

func noon() time.Time {
	return time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
}

func tableOver(t *testing.T) (*picturetable.Table, *clock) {
	t.Helper()
	s, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	db, tx, q := s.TableParts()
	c := &clock{now: noon()}
	var n int
	ids := func() string { n++; return "id-" + strconv.Itoa(n) }
	return picturetable.New(picturetable.Dialect{DB: db, Tx: tx, Q: q}, braintest.Settings(), c.Now, ids), c
}

func held(source string, at time.Time, holder brain.Holder, handler string, keys ...brain.Key) brain.Happening {
	return brain.Happening{
		Tool: toolStripe, SourceID: source, At: at, FromKind: brain.FromTool, FromName: toolStripe, What: "signed-up",
		Handler: handler, Touches: []brain.Touch{{Kind: kindSignup, Keys: keys, Holder: &holder}},
	}
}

func customer(id string) brain.Key {
	return brain.Key{Tool: toolStripe, Name: "customer", Value: id}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type event struct {
	name  string
	value map[string]any
}

func recorder(into *[]event) func(context.Context, string, string, map[string]any) {
	return func(_ context.Context, _, name string, value map[string]any) {
		*into = append(*into, event{name: name, value: value})
	}
}

func agentHolder() brain.Holder {
	return brain.Holder{Kind: brain.HolderAgent, Name: onboarding}
}
