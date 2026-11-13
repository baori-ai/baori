package knowledge

import (
	"encoding/json"
	"strconv"
	"strings"
)

// MediaNotionBlocks is the type a Notion block list answer states in its type field, which the Notion package names
// as the media of its read tool.
const MediaNotionBlocks = "block"

type notionRichText struct {
	RichText []struct {
		PlainText string `json:"plain_text"`
	} `json:"rich_text"`
}

// notionMark is the Markdown each block kind read is written with: headings open passages; paragraphs, list items,
// to-dos, quotes, callouts and toggles are their text. Any other kind is not read.
func notionMark(kind string) (string, bool) {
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

// notionLine is one block as a line of Markdown, empty for a block of a kind not read or with no text.
func notionLine(block map[string]json.RawMessage) (string, bool) {
	var kind string
	_ = json.Unmarshal(block["type"], &kind)
	mark, known := notionMark(kind)
	if !known {
		return "", false
	}
	var content notionRichText
	_ = json.Unmarshal(block[kind], &content)
	var line strings.Builder
	for _, part := range content.RichText {
		line.WriteString(part.PlainText)
	}
	text := strings.TrimSpace(strings.ReplaceAll(line.String(), "\n", " "))
	if text == "" {
		return "", true
	}
	return mark + text, true
}

// notionTextOf reads a Notion page's blocks, a JSON list, as Markdown, each block it reads in order. A page with no
// block it reads is not read, with the count of blocks of other kinds in its reason.
func notionTextOf(name string, body []byte) (string, *Skip) {
	var blocks []map[string]json.RawMessage
	if err := json.Unmarshal(body, &blocks); err != nil {
		return "", &Skip{Name: name, Reason: "a Notion block list that cannot be read"}
	}
	lines, other := []string{}, 0
	for _, block := range blocks {
		line, known := notionLine(block)
		if !known {
			other++
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return "", &Skip{Name: name, Reason: NotReadReason + ": no text block, " + strconv.Itoa(other) +
			" blocks of other kinds"}
	}
	return strings.Join(lines, "\n\n") + "\n", nil
}
