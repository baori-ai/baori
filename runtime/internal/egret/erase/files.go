package erase

import (
	"context"

	"github.com/baori-ai/baori/runtime/internal/subjects/records"
)

// Files is a folder of record files on the server as one part an erase reaches, such as the run logs. A record holds
// a case when one of its values is the case fingerprint, and a subject when one of its values is the subject's salted
// digest as the guard keys it (Target.Digest), never the subject's id, so a short or common id such as 1 or production
// never matches an unrelated field. Erase removes only the matching records: a file keeps every other record and goes
// only when nothing is left (package records). Links are never followed; a folder that is not there holds nothing.
type Files struct {
	// PartName is the part's receipt name, such as run_logs.
	PartName string
	// Dir is the folder, read with every folder below it.
	Dir string
}

var _ Part = Files{}

// Name names the part on the receipt.
func (f Files) Name() string { return f.PartName }

// Erase removes every record that holds the target and says how many it removed. A subject the guard gave no digest
// for matches nothing.
func (f Files) Erase(ctx context.Context, target Target) (int, error) {
	value := target.Fingerprint
	if target.Scope == ScopeSubject {
		value = target.Digest
	}
	return records.Folder{Dir: f.Dir}.Erase(ctx, records.Holding(value))
}
