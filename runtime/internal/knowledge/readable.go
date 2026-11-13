package knowledge

import (
	"bytes"
	"encoding/csv"
	"mime"
	"strings"
	"unicode/utf8"
)

// The media types a connection source's read answers in that sync turns into text, as the Drive finding of
// 2026-11-13 admits them. Any other type, PDF and Word included, is counted as not read.
const (
	MediaText     = "text/plain"
	MediaMarkdown = "text/markdown"
	MediaCSV      = "text/csv"
)

// The Google Workspace types and the type each is exported as for reading.
var exports = map[string]string{
	"application/vnd.google-apps.document":     MediaMarkdown,
	"application/vnd.google-apps.presentation": MediaText,
	"application/vnd.google-apps.spreadsheet":  MediaCSV,
}

// ExportOf is the media type a Workspace file is exported as to be read, or false for a file read as it is.
func ExportOf(mediaType string) (string, bool) {
	export, ok := exports[mediaType]
	return export, ok
}

// NotReadReason is the sentence a document of a type sync does not read is listed with.
const NotReadReason = "not a type sync reads at launch"

// Readable turns a read answer into document text by the media type the read tool names: plain text and Markdown as
// they are, CSV as a Markdown table so each row stays whole. Any other type, a body that is not UTF-8, or one over
// the size limit gives a skip with its reason and never the text.
func Readable(name, mediaType string, body []byte) (string, *Skip) {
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
