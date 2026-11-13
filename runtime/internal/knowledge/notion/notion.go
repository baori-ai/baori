// Package notion reads a Notion page's block list as Markdown text for a knowledge sync.
package notion

import (
	"encoding/json"
	"errors"
	"strings"
)

// MediaBlocks is the type a Notion block list answer states in its type field, which the Notion package names as the
// media of its read tool.
const MediaBlocks = "block"

// ErrList marks a block list that cannot be read as JSON.
var ErrList = errors.New("a Notion block list that cannot be read")

type richText struct {
	RichText []struct {
		PlainText string `json:"plain_text"`
	} `json:"rich_text"`
}

// mark is the Markdown each block kind read is written with: headings open passages; paragraphs, list items, to-dos,
// quotes, callouts and toggles are their text. Any other kind is not read.
func mark(kind string) (string, bool) {
	switch kind {
	case "heading_1":
		return "# ", true
	case "heading_2":
		return "## ", true
	case "heading_3":
		return "### ", true
	case "bulleted_list_item", "to_do":
		return "- ", true
	case "numbered_list_item":
		return "1. ", true
	case "quote":
		return "> ", true
	case "paragraph", "toggle", "callout":
		return "", true
	default:
		return "", false
	}
}

// line is one block as a line of Markdown, empty for a block of a kind not read or with no text.
func line(block map[string]json.RawMessage) (string, bool) {
	var kind string
	_ = json.Unmarshal(block["type"], &kind)
	prefix, known := mark(kind)
	if !known {
		return "", false
	}
	var content richText
	_ = json.Unmarshal(block[kind], &content)
	var joined strings.Builder
	for _, part := range content.RichText {
		joined.WriteString(part.PlainText)
	}
	text := strings.TrimSpace(strings.ReplaceAll(joined.String(), "\n", " "))
	if text == "" {
		return "", true
	}
	return prefix + text, true
}

// Text reads a page's blocks, a JSON list, as Markdown, each block it reads in order, and counts the blocks of other
// kinds. The text is empty when no block is read.
func Text(body []byte) (string, int, error) {
	var blocks []map[string]json.RawMessage
	if err := json.Unmarshal(body, &blocks); err != nil {
		return "", 0, ErrList
	}
	lines, other := []string{}, 0
	for _, block := range blocks {
		text, known := line(block)
		if !known {
			other++
		}
		if text != "" {
			lines = append(lines, text)
		}
	}
	if len(lines) == 0 {
		return "", other, nil
	}
	return strings.Join(lines, "\n\n") + "\n", other, nil
}
