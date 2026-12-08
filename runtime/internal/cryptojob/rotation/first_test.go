package rotation_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
)

// failList fails the store's List.
const failList = "List"

// The first server-signing generation is added at start-up, announced at once with one key per long-lived lock; a
// store that holds one gains none.
func TestTheFirstServerSigningGenerationIsAddedOnceAndUsableAtOnce(t *testing.T) {
	ctx := context.Background()
	c := &clock{now: start()}
	store := keystore.Open(keystore.Memory())
	s := scheduleOn(t, store, c, slog.New(slog.DiscardHandler))
	added, err := s.First(ctx)
	if err != nil || len(added) != len(loaded(t).Signing.LongLived) {
		t.Fatalf("first gave %+v %v", added, err)
	}
	if current := currentIDs(t, store, keystore.PurposeServerSigning, c.Now()); len(current) != len(added) {
		t.Fatalf("the first generation is not current at once: %v", current)
	}
	if again, err := s.First(ctx); err != nil || len(again) != 0 {
		t.Fatalf("a second first gave %+v %v", again, err)
	}
	if _, err := scheduleOn(t, brokenStore{Store: store, fail: failList}, c, nil).First(ctx); err == nil {
		t.Fatal("a store that cannot list gave no error")
	}
}
