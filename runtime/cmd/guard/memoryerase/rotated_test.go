package memoryerase_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/memoryerase"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	memorywire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// rotatedUnder gives the subject as digested under each key, as rotation.Subjects does over the key store.
func rotatedUnder(keys ...[]byte) func(context.Context, string, string, string) ([]memorywire.Subject, error) {
	return func(_ context.Context, tenant, kind, id string) ([]memorywire.Subject, error) {
		out := make([]memorywire.Subject, 0, len(keys))
		for _, key := range keys {
			digest, err := memoryrules.Digest(key, kind, id)
			if err != nil {
				return nil, err
			}
			out = append(out, memorywire.Subject{Tenant: tenant, SubjectKind: kind, SubjectDigest: digest})
		}
		return out, nil
	}
}

// @obligation AC-27
// An erase reaches the subject's records under a memory key the key store's rotation made, each digest once and
// never the start key's twice; a key store that cannot be read fails the erase.
func TestAC27TheEraseReachesRecordsUnderAKeyTheRotationMade(t *testing.T) {
	start, current, rotated := keyOf(1), keyOf(2), keyOf(4)
	driver := fake.New()
	put(t, driver, rotated, "notes")
	put(t, driver, current, "orders")
	put(t, driver, start, "kept")
	runs, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runs.Close() })
	keys := func() ([]byte, []byte, error) { return current, nil, nil }
	subjects.Register(memoryerase.PreviousKeyRecords{
		Driver: driver, Start: start, Keys: keys, Rotated: rotatedUnder(start, rotated, current),
	})
	t.Cleanup(func() { subjects.Unregister(memoryerase.PreviousKeyPart) })
	s := &subjects.Service{Store: runs, Memory: &memorystep.Store{Driver: driver, Name: fake.Name, Key: start}}
	erased, err := s.Erase(context.Background(), subjects.Asked{Kind: kind, ID: id})
	if err != nil || erased.Parts[memoryerase.PreviousKeyPart] != 2 {
		t.Fatalf("erased %+v (%v), want the records under the rotated and the current key", erased, err)
	}
	down := errors.New("the key store is down")
	subjects.Register(memoryerase.PreviousKeyRecords{
		Driver: driver, Start: start, Keys: keys,
		Rotated: func(context.Context, string, string, string) ([]memorywire.Subject, error) { return nil, down },
	})
	if _, err := s.Erase(context.Background(), subjects.Asked{Kind: kind, ID: id}); !errors.Is(err, down) {
		t.Fatalf("a key store that cannot be read gave %v", err)
	}
}
