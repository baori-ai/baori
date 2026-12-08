package memoryerase_test

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/memoryerase"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	memorywire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

const (
	kind = "customer"
	id   = "ana@example.com"
)

func keyOf(fill byte) []byte { return bytes.Repeat([]byte{fill}, 32) }

// put writes one record about the subject digested under key, in the named memory.
func put(t *testing.T, driver memorywire.Driver, key []byte, memory string) {
	t.Helper()
	_, err := driver.PutIfVersion(context.Background(), memorywire.Put{
		Key: memorywire.Key{
			Tenant: memoryrules.DefaultTenant, Memory: memory, SubjectKind: kind,
			SubjectDigest: memorytest.Digest(t, key, kind, id),
		},
		Body: memorywire.Body{Envelope: memorywire.Envelope{Written: time.Unix(1, 0).UTC()}},
	})
	if err != nil {
		t.Fatal(err)
	}
}

// service is a subject service whose guard digests under start, with the previous key part reading keys.
func service(t *testing.T, driver memorywire.Driver, start []byte, keys memoryrules.Rotation) *subjects.Service {
	t.Helper()
	runs, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runs.Close() })
	subjects.Register(memoryerase.PreviousKeyRecords{Driver: driver, Start: start, Keys: keys})
	t.Cleanup(func() { subjects.Unregister(memoryerase.PreviousKeyPart) })
	return &subjects.Service{Store: runs, Memory: &memorystep.Store{Driver: driver, Name: fake.Name, Key: start}}
}

// @obligation AC-27
func TestAC27SaltGatedRefusesUntilTheSaltIsSet(t *testing.T) {
	driver := fake.New()
	put(t, driver, keyOf(1), "notes")
	subject := memorywire.Subject{
		Tenant: memoryrules.DefaultTenant, SubjectKind: kind, SubjectDigest: memorytest.Digest(t, keyOf(1), kind, id),
	}
	salt := ""
	gated := memoryerase.SaltGated{Driver: driver, Salt: func() string { return salt }}
	if removed, err := gated.DeleteSubject(context.Background(), subject); !errors.Is(err, subjects.ErrNoSalt) ||
		removed != 0 {
		t.Fatalf("with no salt: %d removed, %v; want a refusal naming the salt", removed, err)
	}
	salt = "the operator's own"
	if removed, err := gated.DeleteSubject(context.Background(), subject); err != nil || removed != 1 {
		t.Fatalf("with the salt: %d removed, %v; want the record erased", removed, err)
	}
}

// @obligation AC-26
func TestAC26ThePreviousKeyPartShowsAndErasesTheOtherKeysRecords(t *testing.T) {
	start, current, previous := keyOf(1), keyOf(2), keyOf(3)
	driver := fake.New()
	put(t, driver, current, "notes")
	put(t, driver, current, memoryrules.MarkerMemory)
	put(t, driver, previous, "orders")
	put(t, driver, start, "kept")
	keys := func() ([]byte, []byte, error) { return current, previous, nil }
	s := service(t, driver, start, keys)
	shown, err := s.Show(context.Background(), subjects.Asked{Kind: kind, ID: id})
	if err != nil || len(shown.Parts[memoryerase.PreviousKeyPart]) != 2 {
		t.Fatalf("shown %v (%v), want the two records under the other keys, the marker left out", shown.Parts, err)
	}
	erased, err := s.Erase(context.Background(), subjects.Asked{Kind: kind, ID: id})
	if err != nil || erased.Parts[memoryerase.PreviousKeyPart] != 3 ||
		!slices.Contains(erased.Notes, memoryerase.OlderKeysSentence) {
		t.Fatalf("erased %+v (%v), want the three records under the other keys and the older keys sentence", erased, err)
	}
}

func TestThePreviousKeyPartSkipsTheStartKeyAndPassesARotationFailure(t *testing.T) {
	start := keyOf(1)
	driver := fake.New()
	put(t, driver, start, "kept")
	unread := errors.New("the previous key is not hex")
	for name, keys := range map[string]memoryrules.Rotation{
		"only the start key": func() ([]byte, []byte, error) { return start, nil, nil },
		"a rotation failure": func() ([]byte, []byte, error) { return nil, nil, unread },
	} {
		part := memoryerase.PreviousKeyRecords{Driver: driver, Start: start, Keys: keys}
		if part.Name() != memoryerase.PreviousKeyPart || part.Note() != memoryerase.OlderKeysSentence {
			t.Fatalf("the part is named %q with the note %q", part.Name(), part.Note())
		}
		if shown, err := part.Show(context.Background(), memoryrules.DefaultTenant, kind, "d"); len(shown) != 0 ||
			err != nil {
			t.Fatalf("%s: with no asked id the part showed %v (%v)", name, shown, err)
		}
		s := service(t, driver, start, keys)
		erased, err := s.Erase(context.Background(), subjects.Asked{Kind: kind, ID: id})
		failed := name == "a rotation failure"
		if failed != errors.Is(err, unread) || (!failed && erased.Parts[memoryerase.PreviousKeyPart] != 0) {
			t.Errorf("%s: erased %+v (%v)", name, erased, err)
		}
	}
}
