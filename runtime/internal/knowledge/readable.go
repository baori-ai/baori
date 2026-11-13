package knowledge

import (
	"bytes"
	"encoding/csv"
	"mime"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/baori-ai/baori/runtime/internal/knowledge/notion"
)

// The media types a connection source's read answers in that sync turns into text, as the Drive finding of
// 2026-11-13 admits them. Any other type, PDF and Word included, is counted as not read.
const (
	MediaText     = "text/plain"
	MediaMarkdown = "text/markdown"
	MediaCSV      = "text/csv"
)

// ExportOf is the media type a Google Workspace file is exported as to be read, or false for a file read as it is.
func ExportOf(mediaType string) (string, bool) {
	switch mediaType {
	case "application/vnd.google-apps.document":
		return MediaMarkdown, true
	case "application/vnd.google-apps.presentation":
		return MediaText, true
	case "application/vnd.google-apps.spreadsheet":
		return MediaCSV, true
	default:
		return "", false
	}
}

// NotReadReason is the sentence a document of a type sync does not read is listed with.
const NotReadReason = "not a type sync reads at launch"

// Readable turns a read answer into document text by the media type the read tool names: plain text and Markdown as
// they are, CSV as a Markdown table so each row stays whole. Any other type, a body that is not UTF-8, or one over
// the size limit gives a skip with its reason and never the text.
func Readable(name, mediaType string, body []byte) (string, *Skip) {
	if mediaType == notion.MediaBlocks && len(body) <= MaxDocumentBytes {
		return notionTextOf(name, body)
	}
	media, _, err := mime.ParseMediaType(mediaType)
	switch {
	case err != nil:
		return "", &Skip{Name: name, Reason: NotReadReason}
	case len(body) > MaxDocumentBytes:
		return "", &Skip{Name: name, Reason: "over the size limit or unreadable"}
	case !utf8.Valid(body):
		return "", &Skip{Name: name, Reason: "not text in UTF-8"}
	}
	switch media {
	case MediaText, MediaMarkdown:
		return string(body), nil
	case MediaCSV:
		return tableOf(name, body)
	default:
		return "", &Skip{Name: name, Reason: NotReadReason}
	}
}

// notionTextOf reads a Notion block list, and counts a page with no block it reads as not read, with the count of
// blocks of other kinds in its reason.
func notionTextOf(name string, body []byte) (string, *Skip) {
	text, other, err := notion.Text(body)
	switch {
	case err != nil:
		return "", &Skip{Name: name, Reason: err.Error()}
	case text == "":
		return "", &Skip{Name: name, Reason: NotReadReason + ": no text block, " + strconv.Itoa(other) +
			" blocks of other kinds"}
	}
	return text, nil
}

func tableOf(name string, body []byte) (string, *Skip) {
	reader := csv.NewReader(bytes.NewReader(body))
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		return "", &Skip{Name: name, Reason: "a table that cannot be read as CSV"}
	}
	var text strings.Builder
	for i, row := range rows {
		cells := make([]string, len(row))
		for j, cell := range row {
			cells[j] = strings.ReplaceAll(strings.ReplaceAll(cell, "|", `\|`), "\n", " ")
		}
		text.WriteString("| " + strings.Join(cells, " | ") + " |\n")
		if i == 0 {
			text.WriteString(strings.Repeat("| --- ", len(row)) + "|\n")
		}
	}
	return text.String(), nil
}
