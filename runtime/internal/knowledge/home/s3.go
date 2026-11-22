package home

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// S3 is the shape of the S3 package's tools: a document is the object at the key folder/name.json, listed by prefix
// from an XML answer, read by its key.
type S3 struct{}

var _ Shape = S3{}

const (
	objectSuffix = ".json"
	keyField     = "Key"
	bodyField    = "body"
)

type listing struct {
	Truncated bool   `xml:"IsTruncated"`
	Next      string `xml:"NextContinuationToken"`
	Contents  []struct {
		Key  string `xml:"Key"`
		ETag string `xml:"ETag"`
	} `xml:"Contents"`
}

func keyOf(folder, name string) string {
	return strings.TrimSuffix(folder, "/") + "/" + name + objectSuffix
}

// StoreInput names the object and holds its text.
func (S3) StoreInput(folder, name, text string) map[string]any {
	return map[string]any{keyField: keyOf(folder, name), bodyField: text}
}

// ListInput lists the folder's objects, from the continuation token when there is one.
func (S3) ListInput(folder, cursor string) map[string]any {
	input := map[string]any{"list-type": "2", "prefix": strings.TrimSuffix(folder, "/") + "/"}
	if cursor != "" {
		input["continuation-token"] = cursor
	}
	return input
}

// Entries reads one page of the XML listing: the objects of the folder with their ETags and the next token.
func (S3) Entries(answer any, folder string) ([]Entry, string, error) {
	var page listing
	if err := xml.Unmarshal([]byte(text(fields(answer)["content"])), &page); err != nil {
		return nil, "", fmt.Errorf("%w: %w", errShape, err)
	}
	prefix := strings.TrimSuffix(folder, "/") + "/"
	var found []Entry
	for _, one := range page.Contents {
		if !strings.HasPrefix(one.Key, prefix) || !strings.HasSuffix(one.Key, objectSuffix) {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(one.Key, prefix), objectSuffix)
		found = append(found, Entry{Name: name, Address: one.Key, ETag: one.ETag})
	}
	if !page.Truncated {
		return found, "", nil
	}
	return found, page.Next, nil
}

// UpdateInput replaces the object at the entry's key.
func (S3) UpdateInput(entry Entry, text string) map[string]any {
	return map[string]any{keyField: entry.Address, bodyField: text}
}

// ReadInput reads the object at the entry's key.
func (S3) ReadInput(entry Entry) map[string]any {
	return map[string]any{keyField: entry.Address}
}

// Stored is the ETag a put answered.
func (S3) Stored(answer any) string {
	return text(fields(answer)["etag"])
}

// Body is the text a get answered.
func (S3) Body(answer any) string {
	return text(fields(answer)["content"])
}
