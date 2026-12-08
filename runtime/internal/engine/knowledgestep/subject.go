package knowledgestep

import (
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/memory"
)

// ErrNoKey marks a search limited to a subject on a guard with no key to digest the subject with.
var ErrNoKey = errors.New("this guard has no key to name a subject with")

// about limits a search to the subject .about gave, by its digest. Only a trusted value may name a subject (ruling B),
// and the id never leaves the guard.
func (s *Store) about(line Line, query *knowledge.Query) error {
	kind := line.Step.SubjectKind
	if kind == "" {
		return nil
	}
	if line.SubjectUntrusted {
		return memory.UntrustedSubject(line.Step.Set, line.SubjectReads)
	}
	id, err := memory.SubjectOf(line.Step.Set, line.Subject)
	if err != nil {
		return err
	}
	if len(s.Key) == 0 {
		return fmt.Errorf("%w: %s is searched about a %s; set %s", ErrNoKey, line.Step.Set, kind, memory.KeyEnv)
	}
	digest, err := memory.Digest(s.Key, kind, id)
	if err != nil {
		return err
	}
	query.SubjectKind, query.SubjectDigest = kind, digest
	return nil
}
