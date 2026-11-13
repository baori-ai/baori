// Package knowledge holds the guard's knowledge rules. A driver stores passages and finds them by words; the guard
// cuts documents, ranks, fills the budget, drops repeats, sets the data class and marks every passage untrusted.
package knowledge

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// addressStep joins a passage's title and the headings above it into its address.
const addressStep = " > "

// MaxPassageBytes is the size past which a section is cut again at its paragraphs, never inside one.
const MaxPassageBytes = 1024

// Doc is one document as a source gives it: its id, title, text with headings, source, class and last change.
type Doc struct {
	ID        string
	Title     string
	Text      string
	Source    wire.PassageSource
	DataClass string
	Date      time.Time
}

// section is the text under one heading, as whole blocks: a paragraph, a list, a table or a fenced block.
type section struct {
	path   []string
	blocks []string
}

// Version is a document's version: a digest of its title and text, so a changed document is a new version.
func Version(doc Doc) string {
	sum := sha256.Sum256([]byte(doc.Title + "\x00" + doc.Text))
	return "sha256:" + hex.EncodeToString(sum[:])[:16]
}

// Cut splits a document by its structure (6.6 points 1 and 2): at headings, then at paragraphs when a section is
// long. A block is never cut in half, and every passage keeps its address, the title and the headings above it.
func Cut(doc Doc) []wire.Passage {
	version := Version(doc)
	var passages []wire.Passage
	for _, part := range sectionsOf(doc.Text) {
		address := strings.Join(append([]string{doc.Title}, part.path...), addressStep)
		for i, text := range grouped(part.blocks) {
			at := address
			if i > 0 {
				at = fmt.Sprintf("%s (%d)", address, i+1)
			}
			passages = append(passages, wire.Passage{
				Text: text, Address: at, Document: doc.ID, Source: doc.Source, DataClass: doc.DataClass,
				Date: doc.Date.UTC(), Version: version, Untrusted: true,
			})
		}
	}
	return passages
}

// Unheaded tells whether a cut document has no headings: no passage of it sits under a heading below its title. The
// sync report reads this, since the text a passage keeps no longer holds the heading it was cut at.
func Unheaded(doc wire.Document) bool {
	for _, passage := range doc.Passages {
		if strings.Contains(passage.Address, addressStep) {
			return false
		}
	}
	return true
}

func sectionsOf(text string) []section {
	var parts []section
	current := section{}
	reader := blockReader{}
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		level, title := headingOf(line)
		if level == 0 || reader.fenced {
			reader.add(line, &current)
			continue
		}
		reader.flush(&current)
		if len(current.blocks) > 0 {
			parts = append(parts, current)
		}
		path := current.path[:min(level-1, len(current.path))]
		current = section{path: append(append([]string{}, path...), title)}
	}
	reader.flush(&current)
	if len(current.blocks) > 0 {
		parts = append(parts, current)
	}
	return parts
}

// blockReader gathers lines into whole blocks: a blank line ends one, except inside a fenced block.
type blockReader struct {
	lines  []string
	fenced bool
}

func (b *blockReader) add(line string, into *section) {
	if strings.HasPrefix(strings.TrimSpace(line), "```") {
		b.fenced = !b.fenced
	}
	if strings.TrimSpace(line) == "" && !b.fenced {
		b.flush(into)
		return
	}
	b.lines = append(b.lines, line)
}

func (b *blockReader) flush(into *section) {
	if text := strings.TrimSpace(strings.Join(b.lines, "\n")); text != "" {
		into.blocks = append(into.blocks, text)
	}
	b.lines = nil
}

func headingOf(line string) (int, string) {
	trimmed := strings.TrimLeft(line, "#")
	level := len(line) - len(trimmed)
	if level == 0 || level > 6 || !strings.HasPrefix(trimmed, " ") {
		return 0, ""
	}
	return level, strings.TrimSpace(trimmed)
}

// grouped joins a section's blocks into passages of at most MaxPassageBytes, a block too long alone staying whole.
func grouped(blocks []string) []string {
	var passages []string
	current := ""
	for _, block := range blocks {
		switch {
		case current == "":
			current = block
		case len(current)+2+len(block) <= MaxPassageBytes:
			current += "\n\n" + block
		default:
			passages = append(passages, current)
			current = block
		}
	}
	if current != "" {
		passages = append(passages, current)
	}
	return passages
}
