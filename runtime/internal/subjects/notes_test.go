package subjects_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	mwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// notedPart erases nothing and says what it could not reach.
type notedPart struct{ name, note string }

func (p notedPart) Name() string { return p.name }

func (notedPart) Show(context.Context, string, string, string) ([]map[string]any, error) {
	return nil, nil
}

func (notedPart) Erase(context.Context, string, string, string) (int, error) { return 0, nil }

func (p notedPart) Note() string { return p.note }

// unsalted refuses the erase the way a guard with no erase salt does.
type unsalted struct{ *fake.Driver }

func (unsalted) DeleteSubject(context.Context, mwire.Subject) (int, error) {
	return 0, fmt.Errorf("BAORI_ERASE_SALT is not set, so nothing was erased: %w", subjects.ErrNoSalt)
}

// @obligation AC-28
// TestAC28EachPartsNoteReachesTheEraseAnswer finds a part's note in the erase answer and a part with an empty note
// or no note adding nothing.
func TestAC28EachPartsNoteReachesTheEraseAnswer(t *testing.T) {
	k := keptAbout(t)
	k.service.Parts = []hooks.SubjectPart{
		notedPart{name: "older keys", note: "Records under older keys may remain."},
		notedPart{name: "quiet"},
		subjects.FilesPart{PartName: "files", Dir: t.TempDir()},
	}
	erased, err := k.service.Erase(context.Background(), subjects.Asked{Kind: customer, ID: c42})
	if err != nil || !slices.Equal(erased.Notes, []string{"Records under older keys may remain."}) {
		t.Fatalf("erase gave notes %q (%v), want the one note", erased.Notes, err)
	}
}

// @obligation AC-27
// TestAC27AnEraseWithNoSaltAnswersConflict finds the erase route answering 409 when the guard has no erase salt.
func TestAC27AnEraseWithNoSaltAnswersConflict(t *testing.T) {
	k := keptAbout(t)
	k.service.Memory.Driver = unsalted{fake.New()}
	if got := ask(t, k.service, "erase", `{"kind":"customer","id":"c-42"}`); got != http.StatusConflict {
		t.Fatalf("no salt: %d, want 409", got)
	}
}
