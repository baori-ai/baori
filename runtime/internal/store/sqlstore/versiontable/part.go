package versiontable

import (
	"context"

	"github.com/baori-ai/baori/runtime/internal/hooks"
)

// PartName is how subject:show and subject:erase name the entry versions.
const PartName = "entry versions"

// Part is the entry versions as one more place a person's data lives: subject:show lists each kept version of the
// person's entries by its id, family, set, version, origin and state, never its body, and subject:erase forgets them.
type Part struct {
	Versions *Versions
}

var _ hooks.SubjectPart = Part{}

// Name names the part.
func (Part) Name() string {
	return PartName
}

// Show lists the kept versions of a subject's entries in a tenant.
func (p Part) Show(ctx context.Context, tenant, subjectKind, subjectDigest string) ([]map[string]any, error) {
	found, err := p.Versions.query(ctx, `SELECT `+columns+` FROM entry_versions WHERE tenant = ? AND subject_kind = ?
		AND subject_digest = ? ORDER BY family, set_name, entry, version`, tenant, subjectKind, subjectDigest)
	if err != nil {
		return nil, err
	}
	shown := make([]map[string]any, 0, len(found))
	for _, version := range found {
		shown = append(shown, map[string]any{
			"entry": version.Ref.ID(), "family": version.Ref.Family, "set": version.Ref.Set,
			"version": version.Version, "origin": string(version.Provenance.Origin),
			"state": version.Provenance.State, "at": version.At,
		})
	}
	return shown, nil
}

// Erase forgets every kept version of a subject's entries in a tenant.
func (p Part) Erase(ctx context.Context, tenant, subjectKind, subjectDigest string) (int, error) {
	return p.Versions.EraseSubject(ctx, tenant, subjectKind, subjectDigest)
}
