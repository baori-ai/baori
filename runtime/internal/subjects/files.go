package subjects

import (
	"context"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/subjects/records"
)

// FilesPart is a folder of files on the server as one more place a person's data lives: the server's run logs, shadow
// answers and held messages (FR-49). A record names the subject when one of its values is the subject's digest, or
// when it belongs to one of the subject's runs (its run or run_id field). The asked id itself is never searched for,
// so a short id such as 1 or production can never match an unrelated field. Erase removes only the records that name
// the subject: a file keeps every other record and goes only when nothing is left (package records).
type FilesPart struct {
	// PartName names the part on show, erase and the receipt.
	PartName string
	// Dir is the folder the files live in, read with every folder below it. A folder that is not there holds nothing.
	Dir string
	// Open gives a file's plain bytes, such as a held message opened under the guard's sealing secret. A sealed file
	// is one record. Nil reads the bytes as they are.
	Open func(raw []byte) ([]byte, error)
}

var _ hooks.SubjectPart = FilesPart{}

// Name names the part.
func (p FilesPart) Name() string { return p.PartName }

// Show lists the files that hold a record naming the subject by their path under Dir, never their content.
func (p FilesPart) Show(ctx context.Context, _, _, digest string) ([]map[string]any, error) {
	found, err := p.folder().Show(ctx, matchOf(ctx, digest))
	shown := make([]map[string]any, 0, len(found))
	for _, file := range found {
		shown = append(shown, map[string]any{"file": file.File})
	}
	return shown, err
}

// Erase removes every record that names the subject and says how many it removed.
func (p FilesPart) Erase(ctx context.Context, _, _, digest string) (int, error) {
	return p.folder().Erase(ctx, matchOf(ctx, digest))
}

func (p FilesPart) folder() records.Folder {
	return records.Folder{Dir: p.Dir, Open: p.Open}
}

// matchOf names a record by the subject's digest or by one of the subject's runs, as the service gives them.
func matchOf(ctx context.Context, digest string) records.Match {
	return records.Either(records.Holding(digest), records.OnRuns(SubjectRuns(ctx)...))
}
