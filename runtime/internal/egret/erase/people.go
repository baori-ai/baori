package erase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
)

// People is the people documents this server keeps (AF-D93) as one part a subject erase reaches: each file holds one
// document whose people field lists the addresses one test environment may reach. A document names the subject when
// that list holds the subject's id as a whole address, compared without case; no other field is read, so a short id
// such as 1 or production never matches. Only the address is removed: the document keeps every other address and goes
// only when none is left. Its signed payload and bundle hold the address as well, so they are dropped too: the document
// no longer verifies, mail to the other addresses is held, and the owner signs a new one.
type People struct {
	// PartName is the part's receipt name, such as people_documents.
	PartName string
	// Dir is the folder of the people documents, one file each.
	Dir string
}

var _ Part = People{}

// Name names the part on the receipt.
func (p People) Name() string { return p.PartName }

// Erase removes the subject's address from every people document and says from how many.
func (p People) Erase(ctx context.Context, target Target) (int, error) {
	if target.Scope != ScopeSubject || target.Subject.ID == "" || p.Dir == "" {
		return 0, nil
	}
	root, err := os.OpenRoot(p.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("the people documents could not be listed: %w", err)
	}
	defer func() { _ = root.Close() }()
	return eraseAddress(ctx, root, target.Subject.ID)
}

// eraseAddress removes the address from every people document in the root and says from how many.
func eraseAddress(ctx context.Context, root *os.Root, address string) (int, error) {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return 0, fmt.Errorf("the people documents could not be listed: %w", err)
	}
	removed := 0
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		done, err := withoutAddress(root, entry.Name(), address)
		removed += done
		if err = errors.Join(err, ctx.Err()); err != nil {
			return removed, err
		}
	}
	return removed, nil
}

// withoutAddress removes the address from one people document and says whether it was there.
func withoutAddress(root *os.Root, name, address string) (int, error) {
	raw, err := root.ReadFile(name)
	var doc map[string]any
	if err != nil || json.Unmarshal(raw, &doc) != nil {
		return 0, wrapped(err)
	}
	people, _ := doc["people"].([]any)
	kept := slices.DeleteFunc(slices.Clone(people), func(one any) bool {
		text, ok := one.(string)
		return ok && strings.EqualFold(text, address)
	})
	if len(kept) == len(people) {
		return 0, nil
	}
	if len(kept) == 0 {
		return 1, wrapped(root.Remove(name))
	}
	doc["people"] = kept
	delete(doc, "payload")
	delete(doc, "bundle")
	out, _ := json.Marshal(doc)
	temp := "." + name + ".erase"
	err = root.WriteFile(temp, out, 0o600)
	if err == nil {
		err = root.Rename(temp, name)
	}
	if err != nil {
		return 0, wrapped(err)
	}
	return 1, nil
}

// wrapped says a people document could not be changed, or nil.
func wrapped(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("a people document could not be changed: %w", err)
}
