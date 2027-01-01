package knowledge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// Synced is what reading a set's folders in did: documents and passages stored, documents removed because their file
// is gone, and documents with no headings.
type Synced struct {
	Documents    int
	Passages     int
	Removed      int
	Unstructured int
	// PossiblyPersonal counts the documents that look like they hold personal data in a set not marked personal.
	PossiblyPersonal int
}

// ReadFolders reads the folder sources of a set into a driver through a filesystem seam, with no key and no model:
// each document cut, classed and stored, and a document whose file is gone removed. Connection sources wait for the
// sync of run 2.
func ReadFolders(ctx context.Context, driver wire.Driver, fsys fs.FS, set *plan.Step) (Synced, error) {
	var synced Synced
	for _, source := range set.Sources {
		if source.Kind != plan.SourceFolder {
			continue
		}
		docs, err := readFolder(fsys, set, source)
		if err != nil {
			return synced, err
		}
		if err := store(ctx, driver, docs, &synced); err != nil {
			return synced, err
		}
		synced.PossiblyPersonal += possiblyPersonal(set, docs)
		removed, err := removeGone(ctx, driver, wire.Scope{Tenant: Tenant, Set: set.Set, Source: source.Location}, docs)
		synced.Removed += removed
		if err != nil {
			return synced, err
		}
	}
	return synced, nil
}

// possiblyPersonal counts the documents of a set not marked personal whose text looks like personal data.
func possiblyPersonal(set *plan.Step, docs []wire.Document) int {
	if isPersonal(set) {
		return 0
	}
	found := 0
	for _, doc := range docs {
		var text strings.Builder
		for _, passage := range doc.Passages {
			text.WriteString(passage.Text + "\n")
		}
		if len(personalIn(text.String())) > 0 {
			found++
		}
	}
	return found
}

func store(ctx context.Context, driver wire.Driver, docs []wire.Document, synced *Synced) error {
	for _, doc := range docs {
		if _, _, err := driver.StoreDocument(ctx, Tenant, doc); err != nil {
			return fmt.Errorf("the knowledge store could not keep %s: %w", doc.Document, err)
		}
		synced.Documents++
		synced.Passages += len(doc.Passages)
		if Unheaded(doc) {
			synced.Unstructured++
		}
	}
	return nil
}

// removeGone removes the documents of a folder whose file is gone, and gives how many documents went.
func removeGone(ctx context.Context, driver wire.Driver, scope wire.Scope, kept []wire.Document) (int, error) {
	held, err := driver.ListDocuments(ctx, scope)
	if err != nil {
		return 0, fmt.Errorf("the knowledge store could not list %s: %w", scope.Source, err)
	}
	removed := 0
	for _, ref := range held {
		if slices.ContainsFunc(kept, func(doc wire.Document) bool { return doc.Document == ref.Document }) {
			continue
		}
		if _, err := driver.DeleteDocument(ctx, scope, ref.Document); err != nil {
			return removed, fmt.Errorf("the knowledge store could not remove %s: %w", ref.Document, err)
		}
		removed++
	}
	return removed, nil
}

func readFolder(fsys fs.FS, set *plan.Step, source plan.KnowledgeSource) ([]wire.Document, error) {
	var docs []wire.Document
	err := fs.WalkDir(fsys, source.Location, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("the knowledge folder %s cannot be read: %w", source.Location, err)
		}
		if entry.IsDir() || !readable(name) {
			return nil
		}
		doc, err := documentOf(fsys, set, source, name)
		if errors.Is(err, errNotUTF8) {
			return nil
		}
		if err != nil {
			return err
		}
		docs = append(docs, doc)
		return nil
	})
	return docs, err
}

func readable(name string) bool {
	ext := path.Ext(name)
	return ext == ".md" || ext == ".txt"
}

// errNotUTF8 is a file whose bytes are not text in UTF-8: it is skipped and never made into a document.
var errNotUTF8 = errors.New("not text in UTF-8")

func documentOf(fsys fs.FS, set *plan.Step, source plan.KnowledgeSource, name string) (wire.Document, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return wire.Document{}, fmt.Errorf("the knowledge document %s cannot be read: %w", name, err)
	}
	if !utf8.Valid(data) {
		return wire.Document{}, errNotUTF8
	}
	info, err := fs.Stat(fsys, name)
	if err != nil {
		return wire.Document{}, fmt.Errorf("the knowledge document %s cannot be read: %w", name, err)
	}
	class, body := frontMatter(string(data))
	dataClass, err := ClassOf(Placement{Set: set.DataClass, Source: source.DataClass, Document: class, Name: name})
	if err != nil {
		return wire.Document{}, err
	}
	title, text := titled(name, body)
	doc := Doc{
		ID: name, Title: title, Text: text, Source: wire.PassageSource{Name: source.Location},
		DataClass: dataClass, Date: info.ModTime(),
	}
	return wire.Document{
		Set: set.Set, Source: source.Location, Document: name, Version: Version(doc), Passages: Cut(doc),
	}, nil
}

// frontMatter reads the data class a document states between --- lines at its top, and gives the text after them.
func frontMatter(text string) (string, string) {
	rest, opened := strings.CutPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "---\n")
	if !opened {
		return "", text
	}
	head, body, closed := strings.Cut(rest, "\n---\n")
	if !closed {
		return "", text
	}
	for line := range strings.SplitSeq(head, "\n") {
		if value, found := strings.CutPrefix(line, "dataClass:"); found {
			return strings.Trim(strings.TrimSpace(value), `"'`), body
		}
	}
	return "", body
}

// titled is a document's title: its first heading when the text opens with one, else its file name in words.
func titled(name, text string) (string, string) {
	trimmed := strings.TrimLeft(text, "\n")
	if first, rest, _ := strings.Cut(trimmed, "\n"); strings.HasPrefix(first, "# ") {
		return strings.TrimSpace(first[2:]), rest
	}
	base := strings.TrimSuffix(path.Base(name), path.Ext(name))
	return strings.ReplaceAll(base, "-", " "), text
}
