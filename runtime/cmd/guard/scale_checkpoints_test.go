//go:build dockerproofs

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
)

// scaleLanes is the pass mark 3 count: 200 parallel slices write checkpoints with no errors.
const scaleLanes = 200

// Proves AC-4.
// TestAC4TwoHundredParallelSlicesWriteCheckpointsWithNoErrors drives 200 lanes against Postgres in Docker, each lane
// writing its loop's checkpoint, and asserts no lane errored and every final Checkpoint reads back correct. It skips
// cleanly when the Postgres server url is not set, so the default go test stays hermetic.
func TestAC4TwoHundredParallelSlicesWriteCheckpointsWithNoErrors(t *testing.T) {
	address := conformance.PostgresURL(t)
	pool, err := postgres.PoolFrom(os.Getenv)
	if err != nil {
		t.Fatalf("reading the pool settings: %v", err)
	}
	store, err := postgres.Open(context.Background(), "scale-db", address, pool)
	if err != nil {
		t.Fatalf("opening the store: %v", err)
	}
	t.Logf("200 lanes against a pool of %d max open connections", pool.MaxOpenConns)
	defer func() { _ = store.Close() }()
	book := store.Checkpoints()
	prefix := fmt.Sprintf("scale-%d-", time.Now().UnixNano())
	errs := make(chan error, scaleLanes)
	var wg sync.WaitGroup
	for lane := range scaleLanes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cp := checkpoints.Checkpoint{
				Run: prefix + fmt.Sprint(lane), Loop: "made", Count: lane, Status: checkpoints.Finished,
			}
			items := []checkpoints.Item{{Key: fmt.Sprint(lane), Doc: json.RawMessage(`{"ok":true}`)}}
			errs <- book.Save(context.Background(), cp, items)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("a lane errored writing its checkpoint: %v", err)
		}
	}
	for lane := range scaleLanes {
		cp, found, err := book.Checkpoint(context.Background(), prefix+fmt.Sprint(lane), "made")
		if err != nil || !found || cp.Count != lane || cp.Status != checkpoints.Finished {
			t.Fatalf("lane %d read back %+v found=%v (%v)", lane, cp, found, err)
		}
	}
}
