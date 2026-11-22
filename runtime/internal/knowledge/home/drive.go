package home

import (
	"fmt"
	"strings"
)

// Drive is the shape of the Google Drive package's tools: a document is the file named name.json in the folder whose
// id the set names, listed by a parent query, read and updated by its file id, with its version as the precondition.
type Drive struct{}

var _ Shape = Drive{}

// StoreInput names the file, its folder and holds its text.
func (Drive) StoreInput(folder, name, text string) map[string]any {
	return map[string]any{"uploadType": "multipart", "name": name + objectSuffix, "parent": folder, bodyField: text}
}

// ListInput lists the files whose parent is the folder, from the page token when there is one.
func (Drive) ListInput(folder, cursor string) map[string]any {
	input := map[string]any{"q": fmt.Sprintf("'%s' in parents and trashed = false", folder)}
	if cursor != "" {
		input["pageToken"] = cursor
	}
	return input
}

// Entries reads one page of the files listing: each file's name, id and version.
func (Drive) Entries(answer any, _ string) ([]Entry, string, error) {
	got := fields(answer)
	list, ok := got["files"].([]any)
	if !ok && got["files"] != nil {
		return nil, "", errShape
	}
	var found []Entry
	for _, item := range list {
		file := fields(item)
		name := text(file["name"])
		if text(file["id"]) == "" || !strings.HasSuffix(name, objectSuffix) {
			continue
		}
		found = append(found, Entry{
			Name: strings.TrimSuffix(name, objectSuffix), Address: text(file["id"]), ETag: text(file["version"]),
		})
	}
	return found, text(got["nextPageToken"]), nil
}

// UpdateInput replaces the text of the file at the entry's id.
func (Drive) UpdateInput(entry Entry, text string) map[string]any {
	return map[string]any{"fileId": entry.Address, "uploadType": "media", bodyField: text}
}

// ReadInput downloads the file at the entry's id.
func (Drive) ReadInput(entry Entry) map[string]any {
	return map[string]any{"fileId": entry.Address}
}

// Stored is the version a create or an update answered.
func (Drive) Stored(answer any) string {
	return text(fields(answer)["version"])
}

// Body is the text a download answered.
func (Drive) Body(answer any) string {
	return text(fields(answer)["content"])
}
