package engine_test

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/ratelimit"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const lanePage = 6

// crowded is a far side that answers 429 to one item, then the answer, and counts the calls open at once by page.
type crowded struct {
	mu    sync.Mutex
	limit float64
	now   int
	calls int
	most  []int
}

func (c *crowded) Call(ctx context.Context, _ connections.Tool, input any) (any, error) {
	fields, _ := input.(map[string]any)
	n, _ := fields["n"].(float64)
	c.mu.Lock()
	page := c.calls / lanePage
	c.calls++
	c.now++
	if page == len(c.most) {
		c.most = append(c.most, 0)
	}
	c.most[page] = max(c.most[page], c.now)
	c.mu.Unlock()
	if n == c.limit {
		ratelimit.Answered(ctx, http.StatusTooManyRequests)
	}
	<-time.After(time.Second)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now--
	return map[string]any{"found": n}, nil
}

// pageBook keeps every checkpoint as it was written.
type pageBook struct {
	checkpoints.Book
	saved []string
}

func (p *pageBook) Save(ctx context.Context, cp checkpoints.Checkpoint, items []checkpoints.Item) error {
	keys := make([]string, len(items))
	for i, item := range items {
		keys[i] = item.Key + string(item.Doc)
	}
	p.saved = append(p.saved, cp.Bookmark+" "+strings.Join(keys, ","))
	return p.Book.Save(ctx, cp, items)
}

type laneRun struct {
	most   []int
	saved  []string
	output any
}

// runInLanes runs a loop over 24 items in pages of six, each item one call of a live tool.
func runInLanes(t *testing.T, limit float64, lanes slice.Lanes, room func() slice.Room) laneRun {
	t.Helper()
	var got laneRun
	inBubble(t, func(b *bench) {
		b.engine.Close()
		far, book := &crowded{limit: limit}, &pageBook{Book: checkpoints.NewInside()}
		b.engine = engine.New(engine.Options{
			Store: b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeLive, IDs: b.ids, Lanes: lanes,
			Connections: trackerConnections(), Tools: trackerTools(), Logger: discardLogger(), Connector: far,
			PageSize: lanePage, Checkpoints: book, StoreRoom: room, Dials: slice.Standard{Every: time.Nanosecond},
		})
		b.gathering(strings.Split("abcdefghijklmnopqrstuvwx", "")...)
		look := strings.Replace(connectorStep(searchIssues, trackerName, readAccess), `"create"`, `"look"`, 1)
		b.stub.On("checked.look", workertest.Script{
			Map: func(req wire.MapRequest) (wire.MapResponse, error) {
				item, _ := req.Context["item"].(map[string]any)
				return wire.MapResponse{Input: map[string]any{"n": item["n"]}}, nil
			},
		})
		loop := `{"id":"checked","kind":"each","reads":["gather.lines"],"itemKey":"sku","steps":[` + look + `]}`
		runID := b.runToRest(decodePlan(b.t, grantedPlan(trackerGrants, gatherStep+","+loop)), nil)
		if status := b.status(runID); status != store.RunCompleted {
			b.t.Fatalf("the run is %s: %+v", status, b.stepResult(runID, "checked/a.look"))
		}
		got = laneRun{most: far.most, saved: book.saved, output: b.stepResult(runID, "checked").Output}
	})
	return got
}

// @obligation AC-59
func TestAC59A429OnPageOneGivesTwoThreeAndFourLanesAndTheResultsAndCheckpointsOfAOneLaneRun(t *testing.T) {
	got := runInLanes(t, 2, slice.Lanes{}, nil)
	if !slices.Equal(got.most, []int{4, 2, 3, 4}) {
		t.Errorf("the pages ran in %v lanes", got.most)
	}
	one := runInLanes(t, 0, slice.Lanes{InOrder: true}, nil)
	if !slices.Equal(one.most, []int{1, 1, 1, 1}) {
		t.Errorf("the one-lane run used %v lanes", one.most)
	}
	if !reflect.DeepEqual(got.output, one.output) || len(one.saved) < 4 || !slices.Equal(got.saved, one.saved) {
		t.Errorf("the lanes gave %v and the checkpoints %v, one lane %v and %v", got.output, got.saved, one.output,
			one.saved)
	}
}

// @obligation AC-60
func TestAC60AShortStorePoolLowersTheLanesOfTheNextPageAndNoPoolLeavesThem(t *testing.T) {
	free := []int{9, 3, 0, 0}
	asked := 0
	got := runInLanes(t, 0, slice.Lanes{}, func() slice.Room {
		asked++
		return slice.Room{Pooled: true, Free: free[asked-1]}
	})
	if !slices.Equal(got.most, []int{4, 2, 1, 1}) {
		t.Errorf("a pool running short gave the pages %v lanes", got.most)
	}
	if none := runInLanes(t, 0, slice.Lanes{}, nil); !slices.Equal(none.most, []int{4, 4, 4, 4}) {
		t.Errorf("a store with no pool gave the pages %v lanes", none.most)
	}
}
