package memoryerase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/memoryerase"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	memorywire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

func olderService(t *testing.T, older func() ([][]byte, error)) (*subjects.Service, memorywire.Driver) {
	t.Helper()
	driver := fake.New()
	start, current, previous := keyOf(1), keyOf(2), keyOf(3)
	s := service(t, driver, start, func() ([]byte, []byte, error) { return current, previous, nil })
	subjects.Register(memoryerase.PreviousKeyRecords{
		Driver: driver, Start: start, Older: older,
		Keys: func() ([]byte, []byte, error) { return current, previous, nil },
	})
	return s, driver
}

// @obligation AC-35
// @obligation LW-14
func TestAC35ShowFindsAndEraseRemovesARecordUnderAKeyTwoRotationsBack(t *testing.T) {
	two, twice := keyOf(4), keyOf(5)
	s, driver := olderService(t, func() ([][]byte, error) { return [][]byte{two, twice, two}, nil })
	put(t, driver, two, "notes")
	put(t, driver, keyOf(6), "unlisted")
	asked := subjects.Asked{Kind: kind, ID: id}
	shown, err := s.Show(context.Background(), asked)
	if err != nil || len(shown.Parts[memoryerase.PreviousKeyPart]) != 1 {
		t.Fatalf("shown %v (%v), want the one record under the listed older key", shown.Parts, err)
	}
	erased, err := s.Erase(context.Background(), asked)
	if err != nil || erased.Parts[memoryerase.PreviousKeyPart] != 1 {
		t.Fatalf("erased %+v (%v), want the record under the older key removed once", erased, err)
	}
	again, err := s.Show(context.Background(), asked)
	if err != nil || len(again.Parts[memoryerase.PreviousKeyPart]) != 0 {
		t.Fatalf("after the erase %v (%v), want none under the listed key", again.Parts, err)
	}
}

// @obligation AC-35
// @obligation LW-14
func TestAC35AnUnsetListBehavesAsTodayAndAMalformedOneIsRefused(t *testing.T) {
	two := keyOf(4)
	for name, older := range map[string]func() ([][]byte, error){
		"nil reader": nil,
		"empty list": func() ([][]byte, error) { return nil, nil },
		"bad entry":  func() ([][]byte, error) { return nil, memoryrules.ErrKey },
	} {
		s, driver := olderService(t, older)
		put(t, driver, two, "notes")
		erased, err := s.Erase(context.Background(), subjects.Asked{Kind: kind, ID: id})
		refused := name == "bad entry"
		if refused != errors.Is(err, memoryrules.ErrKey) || erased.Parts[memoryerase.PreviousKeyPart] != 0 {
			t.Errorf("%s: erased %+v (%v)", name, erased, err)
		}
	}
}
