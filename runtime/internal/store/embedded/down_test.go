package embedded_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func TestTD01M75WA8Y1Ac31TheDownMigrationRemovesTheBucketsSoAnOlderGuardOpensTheStore(t *testing.T) {
	ctx := context.Background()
	path := pathIn(t)
	s := open(t, path)
	take := store.Take{ID: "key:k\x00http\x00/refund", Interval: time.Minute, Burst: 1, Now: time.Now(), Spend: true}
	if taken, err := s.TakeToken(take); !taken.OK || err != nil {
		t.Fatalf("a take at version 4 gave %+v and %v", taken, err)
	}
	for range s.Current() - 3 {
		if err := s.StepDown(ctx); err != nil {
			t.Fatalf("stepping down: %v", err)
		}
	}
	if found, err := s.Version(ctx); found != 3 || err != nil {
		t.Fatalf("after the step down the store is at %d (%v), want 3", found, err)
	}
	err := s.StepDown(ctx)
	if err == nil || !strings.Contains(err.Error(), "schema version 3, which has no way down") {
		t.Errorf("a second step down gave %v, want a sentence", err)
	}
	_ = s.Close()
	olderOpens(t, path, take)
}

func olderOpens(t *testing.T, path string, take store.Take) {
	t.Helper()
	ctx := context.Background()
	older, err := embedded.OpenAt(ctx, path, 3)
	if err != nil {
		t.Fatalf("an older guard could not open the stepped down store: %v", err)
	}
	if _, err := older.TakeToken(take); err == nil {
		t.Error("the buckets table outlived the step down")
	}
	_ = older.Close()
	again := open(t, path)
	defer func() { _ = again.Close() }()
	if taken, err := again.TakeToken(take); !taken.OK || err != nil {
		t.Errorf("after migrating forward again a take gave %+v and %v, want a fresh bucket", taken, err)
	}
}

func TestAC62TheDownMigrationFromFiveRemovesTheSignInsSoAnOlderGuardOpensTheStore(t *testing.T) {
	ctx := context.Background()
	path := pathIn(t)
	s := open(t, path)
	if err := s.SaveSignIn(store.SignIn{Connection: "c", Tenant: "t", Actor: "a", Sealed: "x"}); err != nil {
		t.Fatal(err)
	}
	for range s.Current() - 4 {
		if err := s.StepDown(ctx); err != nil {
			t.Fatalf("stepping down: %v", err)
		}
	}
	if _, err := s.ReadSignIn("c", "t", "a"); err == nil {
		t.Error("the sign-ins outlived the step down")
	}
	_ = s.Close()
	older, err := embedded.OpenAt(ctx, path, 4)
	if err != nil {
		t.Fatalf("an older guard could not open the stepped down store: %v", err)
	}
	_ = older.Close()
}
