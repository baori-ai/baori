package stepuptable_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/stepuptable"

	_ "modernc.org/sqlite"
)

const busyDSN = "?_pragma=busy_timeout(10000)"

var noon = time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC) //nolint:gochecknoglobals // one fixed instant

// replica opens one guard replica's handle on the shared run database.
func replica(t *testing.T, path string) (*sql.DB, *stepuptable.Table) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+busyDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, stepuptable.New(stepuptable.Dialect{DB: db, Q: func(q string) string { return q }})
}

type clock struct{ at time.Time }

func (c *clock) Now() time.Time                             { return c.at }
func (c *clock) Sleep(context.Context, time.Duration) error { return nil }

type accept struct{}

func (accept) VerifyConfirmation(_ context.Context, c string, want stepup.Expected) (stepup.Signed, error) {
	if c != "ok-"+want.Challenge {
		return stepup.Signed{}, errors.New("no")
	}
	return stepup.Signed{Person: want.Person, AuthTime: want.Now, AMR: []string{stepup.MethodPasskey}}, nil
}

func gateOn(store stepup.Store, c *clock) *stepup.Gate {
	return stepup.New(stepup.Config{Environment: "env"}, store, c, accept{})
}

// @obligation AC-27
func TestChallengesAreDurableAcrossReplicasAndRedeemOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.db")
	_, first := replica(t, path)
	_, second := replica(t, path)
	c := &clock{at: noon}
	action := stepup.Action{Kind: stepup.KindSecret, Target: "STRIPE_KEY", BodyHash: stepup.BodyHash([]byte(`{}`))}
	challenge, err := gateOn(first, c).Challenge(context.Background(), "egret#sara", action)
	if err != nil {
		t.Fatal(err)
	}
	if err := gateOn(second, c).Hold(context.Background(), challenge.ID, "ok-"+challenge.ID); err != nil {
		t.Fatalf("another replica could not hold the confirmation: %v", err)
	}
	if won := race([]*stepup.Gate{gateOn(first, c), gateOn(second, c)}, challenge.ID, action); won != 1 {
		t.Fatalf("%d redeems won across two replicas, want exactly one", won)
	}
	record, err := second.Challenge(context.Background(), challenge.ID)
	if err != nil || !record.Used || record.Confirmation != "" || record.Kind != stepup.KindSecret {
		t.Fatalf("the spent challenge reads %+v, %v", record, err)
	}
	if err := gateOn(first, c).Redeem(context.Background(), challenge.ID, "ok-"+challenge.ID, action); !errors.Is(
		err, stepup.ErrUsed) {
		t.Fatalf("a replay answered %v", err)
	}
}

func TestExpiryPurgeAndRefusals(t *testing.T) {
	ctx := context.Background()
	_, table := replica(t, filepath.Join(t.TempDir(), "run.db"))
	c := &clock{at: noon}
	gate := gateOn(table, c)
	action := stepup.Action{Kind: stepup.KindDelete, Target: "agent"}
	old, _ := gate.Challenge(ctx, "egret#sara", action)
	c.at = noon.Add(stepup.DefaultChallengeTTL)
	if err := gate.Redeem(ctx, old.ID, "ok-"+old.ID, action); !errors.Is(err, stepup.ErrExpired) {
		t.Fatalf("a late redeem answered %v", err)
	}
	c.at = noon.Add(2 * time.Hour)
	if _, err := gate.Challenge(ctx, "egret#sara", action); err != nil {
		t.Fatal(err)
	}
	if _, err := table.Challenge(ctx, old.ID); !errors.Is(err, stepup.ErrUnknown) {
		t.Fatalf("a long expired challenge was kept: %v", err)
	}
	if err := table.HoldConfirmation(ctx, "nope", "x"); !errors.Is(err, stepup.ErrUnknown) {
		t.Fatalf("an unknown challenge held a confirmation: %v", err)
	}
	if _, err := table.UseChallenge(ctx, "nope"); !errors.Is(err, stepup.ErrUnknown) {
		t.Fatalf("an unknown challenge was spent: %v", err)
	}
	if len(stepuptable.Down()) != 1 {
		t.Fatal("the step down drops more than the table")
	}
}

func TestAStoreThatCannotBeReachedFailsClosed(t *testing.T) {
	ctx := context.Background()
	db, table := replica(t, filepath.Join(t.TempDir(), "down.db"))
	_ = db.Close()
	if err := table.SaveChallenge(ctx, stepup.Record{ID: "a"}); err == nil {
		t.Fatal("a save on a closed store passed")
	}
	if _, err := table.Challenge(ctx, "a"); err == nil || errors.Is(err, stepup.ErrUnknown) {
		t.Fatalf("a read on a closed store gave %v", err)
	}
	opened, live := replica(t, filepath.Join(t.TempDir(), "live.db"))
	if err := live.SaveChallenge(ctx, stepup.Record{ID: "a", CreatedAt: noon, ExpiresAt: noon}); err != nil {
		t.Fatal(err)
	}
	_ = opened.Close()
	if _, err := live.Challenge(ctx, "a"); err == nil {
		t.Fatal("a read after the store closed passed")
	}
	if err := live.HoldConfirmation(ctx, "a", "x"); err == nil {
		t.Fatal("a hold after the store closed passed")
	}
	if _, err := live.UseChallenge(ctx, "a"); err == nil {
		t.Fatal("a spend after the store closed passed")
	}
	if err := live.SaveChallenge(ctx, stepup.Record{ID: "b"}); err == nil {
		t.Fatal("a save after the store closed passed")
	}
}

// race redeems one challenge eight times at once, half on each replica, and counts the redeems that won.
func race(gates []*stepup.Gate, id string, action stepup.Action) int32 {
	var won atomic.Int32
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			if gates[i%len(gates)].Redeem(context.Background(), id, "", action) == nil {
				won.Add(1)
			}
		})
	}
	wg.Wait()
	return won.Load()
}
