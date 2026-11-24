package frontdesk

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	deskconformance "github.com/baori-ai/baori/runtime/internal/store/conformance/frontdesk"
	desk "github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

// @obligation AC-12
// TestDynamoFrontDeskConformance runs the one suite on the DynamoDB desk, its case empty_tenant_is_refused included.
// @obligation AC-64
func TestDynamoFrontDeskConformance(t *testing.T) {
	deskconformance.Run(t, deskconformance.Harness{Fresh: func(t *testing.T, now func() time.Time) desk.Desk {
		t.Helper()
		_, client := newFake(t)
		if _, err := client.CreateTable(context.Background(), "baori-desk",
			map[string]string{"baori:managed": "true"}); err != nil {
			t.Fatalf("creating the table: %v", err)
		}
		return &Desk{Client: client, Table: "baori-desk", Now: now}
	}})
}

//nolint:gocyclo // one scenario, read top to bottom
func TestATableAlreadyThereIsCreatedOnceWithItsTimeToLive(t *testing.T) {
	fake, client := newFake(t)
	ctx := context.Background()
	if name, err := client.TTL(ctx, "t"); err != nil || name != "" {
		t.Fatalf("a table with no time to live read %q %v", name, err)
	}
	for range 2 {
		arn, err := client.CreateTable(ctx, "t", map[string]string{"a": "b"})
		if err != nil || arn != "arn:table/t" {
			t.Fatalf("creating the table twice gave %q %v", arn, err)
		}
	}
	if name, err := client.TTL(ctx, "t"); err != nil || name != AttrTTL {
		t.Fatalf("the time to live is %q %v", name, err)
	}
	for _, operation := range []string{"CreateTable", "DescribeTable", "UpdateTimeToLive", "DescribeTimeToLive"} {
		fake.fail = map[string]int{operation: http.StatusForbidden}
		_, createErr := client.CreateTable(ctx, "t", nil)
		_, ttlErr := client.TTL(ctx, "t")
		if createErr == nil && ttlErr == nil {
			t.Fatalf("a refused %s went unnoticed", operation)
		}
	}
}

func TestAnUnreachableTableFailsClosedOnEveryCall(t *testing.T) {
	fake, client := newFake(t)
	d := &Desk{Client: client, Table: "t", Now: func() time.Time { return time.Unix(100, 0) }}
	key := desk.Key{Tenant: "t1", Kind: desk.RateLimit, Name: "n"}
	ends := time.Unix(200, 5)
	ctx := context.Background()
	for _, operation := range []string{opPut, opGet, "DeleteItem", "UpdateItem"} {
		fake.fail = map[string]int{operation: http.StatusForbidden}
		_, putErr := d.Put(ctx, desk.Put{Item: desk.Item{Key: key, Value: json.RawMessage(`1`), ExpiresAt: ends}})
		_, _, getErr := d.Get(ctx, key)
		deleteErr := d.Delete(ctx, key)
		_, incErr := d.Increment(ctx, key, 1, ends)
		_, swapErr := d.Swap(ctx, key, desk.Match{}, nil)
		_, swapPutErr := d.Swap(ctx, key, desk.Match{}, &desk.Item{Value: json.RawMessage(`2`), ExpiresAt: ends})
		found := false
		for _, err := range []error{putErr, getErr, deleteErr, incErr, swapErr, swapPutErr} {
			found = found || errors.Is(err, desk.ErrUnreachable)
		}
		if !found {
			t.Fatalf("a refused %s did not fail closed", operation)
		}
	}
	fake.fail = map[string]int{opPut: http.StatusForbidden}
	if _, err := d.Increment(ctx, key, 1, ends); !errors.Is(err, desk.ErrUnreachable) {
		t.Fatalf("an increment that could not start its item gave %v", err)
	}
}

func TestBadKeysAreRefusedBeforeAnyCall(t *testing.T) {
	_, client := newFake(t)
	d := &Desk{Client: client, Table: "t", Now: time.Now}
	bad := desk.Key{Tenant: "t", Kind: "memory", Name: "n"}
	ctx := context.Background()
	_, putErr := d.Put(ctx, desk.Put{Item: desk.Item{Key: bad, ExpiresAt: time.Now()}})
	_, _, getErr := d.Get(ctx, bad)
	_, incErr := d.Increment(ctx, bad, 1, time.Now())
	_, swapErr := d.Swap(ctx, bad, desk.Match{}, nil)
	for _, err := range []error{putErr, getErr, d.Delete(ctx, bad), incErr, swapErr} {
		if !errors.Is(err, desk.ErrRefused) {
			t.Fatalf("a kind off the list gave %v", err)
		}
	}
}

func TestAnIncrementThatKeepsLosingItsRaceStops(t *testing.T) {
	fake, client := newFake(t)
	key := desk.Key{Tenant: "t", Kind: desk.RateLimit, Name: "n"}
	fake.stuck = true
	d := &Desk{Client: client, Table: "t", Now: func() time.Time { return time.Unix(0, 0) }}
	if _, err := d.Increment(context.Background(), key, 1, time.Unix(0, 1)); err == nil {
		t.Fatal("an increment whose item is neither live nor replaceable did not stop")
	}
	if ttlOf(time.Unix(5, 0)) != 5 || ttlOf(time.Unix(5, 1)) != 6 {
		t.Fatal("the time to live seconds do not round up")
	}
}

// countingClock counts the waits it is asked for and returns at once, so a wait is proven without sleeping.
type countingClock struct{ slept int }

func (*countingClock) Now() time.Time { return time.Unix(0, 0) }

func (c *countingClock) Sleep(context.Context, time.Duration) error {
	c.slept++
	return nil
}

// TestATableStillBeingCreatedIsWaitedForBeforeItsTimeToLive covers the real-AWS refusal: DynamoDB answers
// UpdateTimeToLive with ResourceNotFoundException while a new table is CREATING, so CreateTable waits on the
// client's clock until the table has left CREATING, and gives up after a bounded number of checks.
func TestATableStillBeingCreatedIsWaitedForBeforeItsTimeToLive(t *testing.T) {
	for _, tc := range []struct {
		name      string
		creating  int
		wantSlept int
		wantErr   bool
	}{
		{"active at once", 0, 0, false},
		{"creating for three reads", 3, 3, false},
		{"creating past the bound", waitRounds + 1, waitRounds, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake, client := newFake(t)
			clock := &countingClock{}
			client.Call.Clock = clock
			fake.creating = tc.creating
			arn, err := client.CreateTable(context.Background(), "t", nil)
			if gotErr := err != nil; gotErr != tc.wantErr {
				t.Fatalf("error: got %v, want an error %v", err, tc.wantErr)
			}
			if clock.slept != tc.wantSlept {
				t.Fatalf("waits: got %d, want %d", clock.slept, tc.wantSlept)
			}
			if !tc.wantErr && (arn != "arn:table/t" || fake.ttl != AttrTTL) {
				t.Fatalf("got arn %q and time to live %q, want arn:table/t and %s", arn, fake.ttl, AttrTTL)
			}
		})
	}
}
