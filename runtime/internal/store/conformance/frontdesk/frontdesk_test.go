package frontdesk_test

import (
	"context"
	"testing"
	"time"

	deskconformance "github.com/baori-ai/baori/runtime/internal/store/conformance/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// AC-2: the one suite passes the in-process desk, the reference a new backend is held to.
func TestAC2TheOneSuitePassesTheInProcessDesk(t *testing.T) {
	deskconformance.Run(t, deskconformance.Harness{Fresh: func(_ *testing.T, now func() time.Time) frontdesk.Desk {
		return frontdesk.NewInside(now)
	}})
}

// careless keeps nothing and claims every write, the backend a broken driver would be.
type careless struct{}

func (careless) Put(context.Context, frontdesk.Put) (frontdesk.Outcome, error) {
	return frontdesk.Written, nil
}

func (careless) Get(context.Context, frontdesk.Key) (frontdesk.Item, bool, error) {
	return frontdesk.Item{}, false, nil
}
func (careless) Delete(context.Context, frontdesk.Key) error { return nil }
func (careless) Swap(context.Context, frontdesk.Key, frontdesk.Match, *frontdesk.Item) (bool, error) {
	return true, nil
}

func (careless) Increment(context.Context, frontdesk.Key, int64, time.Time) (int64, error) {
	return 0, nil
}

// AC-2: a backend that keeps nothing fails every check of the suite, so a new backend cannot pass by doing nothing.
func TestAC2ABackendThatKeepsNothingFailsEveryCheck(t *testing.T) {
	found := suite.Record(t, func(r suite.T) {
		deskconformance.On(r, deskconformance.Harness{Fresh: func(*testing.T, func() time.Time) frontdesk.Desk {
			return careless{}
		}})
	})
	if len(found) != 11 {
		t.Fatalf("the suite found %d failures, want one per check: %v", len(found), found)
	}
}
