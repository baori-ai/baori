package engine_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	listIssues = "tracker/list-issues"
	pagedEach  = `{"id":"checked","kind":"each","tool":"` + listIssues + `",` +
		`"steps":[{"id":"` + inspect + `","kind":"code","step":"c"}]}`
)

// pagingTracker gives n issues two to a page, its bookmark the place of the next issue, and refuses the bookmark
// expired once, as a far side whose next-page token runs out mid-read.
type pagingTracker struct {
	mu      sync.Mutex
	n       int
	expired string
	calls   int
}

func (p *pagingTracker) Call(_ context.Context, _ connections.Tool, input any) (any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	from := 0
	fields, _ := input.(map[string]any)
	if after, ok := fields["after"].(string); ok {
		if after == p.expired {
			p.expired = ""
			return nil, fmt.Errorf("tracker: %w", connector.ErrGone)
		}
		_, _ = fmt.Sscanf(after, "p%d", &from)
	}
	found := []any{}
	for i := from; i < min(from+2, p.n); i++ {
		found = append(found, map[string]any{"id": fmt.Sprintf("is-%d", i)})
	}
	answer := map[string]any{"issues": found}
	if from+2 < p.n {
		answer["next"] = fmt.Sprintf("p%d", from+2)
	}
	return answer, nil
}

func onPagingEngine(b *bench, tracker *pagingTracker) {
	b.engine.Close()
	tools := trackerTools()
	tools.Tools[listIssues] = connections.Tool{
		Connection: trackerName, Source: connections.SourceMCP, Access: readAccess, Name: "list_issues",
		Hash: searchHash, Pages: &connections.Pages{Bookmark: "after", Next: "next", Items: "issues", ID: "id"},
	}
	b.engine = engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeLive, IDs: b.ids,
		Connections: trackerConnections(), Tools: tools, Logger: discardLogger(), Connector: tracker,
	})
}

func TestAC35ALoopOverAPagedToolWhoseBookmarkExpiresRestartsWithAnEventAndRunsNoItemTwice(t *testing.T) {
	inBubble(t, func(b *bench) {
		tracker := &pagingTracker{n: 5, expired: "p4"}
		onPagingEngine(b, tracker)
		var mu sync.Mutex
		seen := map[string]int{}
		b.stub.On(inspectPath, workertest.Script{
			Execute: func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				mu.Lock()
				defer mu.Unlock()
				seen[itemOf(req)["id"].(string)]++
				return wire.ExecuteResponse{Output: map[string]any{}}, nil
			},
		})
		runID := b.runToRest(decodePlan(b.t, grantedPlan(trackerGrants, pagedEach)), nil)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
		if len(seen) != 5 {
			b.t.Errorf("items run: %v, want all five", seen)
		}
		for id, times := range seen {
			if times != 1 {
				b.t.Errorf("item %s ran %d times", id, times)
			}
		}
		restarted := 0
		for _, event := range b.events(runID) {
			if event.Name == events.NameLoopRestarted {
				restarted++
			}
		}
		expect(b.t, "loop.restarted events", restarted, 1)
		b.expectValidStream(runID)
	})
}

func TestAC35ALoopOverAToolTheGuardCannotCallFailsWithASentence(t *testing.T) {
	inBubble(t, func(b *bench) {
		onPagingEngine(b, &pagingTracker{n: 1})
		step := strings.Replace(pagedEach, listIssues, createIssue, 1)
		if err := b.engine.Check(decodePlan(b.t, grantedPlan(trackerGrants, step))); err == nil {
			b.t.Error("a loop over a write tool was let through")
		}
		runID := b.runToRest(decodePlan(b.t, grantedPlan(`["tracker:write"]`, pagedEach)), nil)
		expect(b.t, "status", b.status(runID), store.RunFailed)
	})
}
