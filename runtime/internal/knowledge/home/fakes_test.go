package home_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

const (
	setPolicies  = "policies"
	setOther     = "other"
	grantS3Put   = "s3/put-object"
	grantS3Get   = "s3/get-object"
	grantS3List  = "s3/list-objects"
	toolGet      = "get-object"
	toolPut      = "put-object"
	toolList     = "list-objects"
	fieldContent = "content"
	fieldName    = "name"
	fieldVersion = "version"
	fieldKey     = "Key"
	fieldBody    = "body"
	wordRefund   = "refund"
)

var errDown = errors.New("connection refused")

type call struct{ Grant string }

type s3Fake struct {
	mu      sync.Mutex
	objects map[string]string
	Calls   []call
	Down    bool
	FailAt  int
	Page    int
}

func newS3() *s3Fake { return &s3Fake{objects: map[string]string{}, Page: 2} }

func tag(body string) string {
	sum := sha256.Sum256([]byte(body))
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

func (f *s3Fake) puts() int {
	n := 0
	for _, c := range f.Calls {
		if c.Grant == grantS3Put {
			n++
		}
	}
	return n
}

func (f *s3Fake) Call(_ context.Context, grant string, input map[string]any) (any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls = append(f.Calls, call{Grant: grant})
	if f.Down || (f.FailAt > 0 && len(f.Calls) == f.FailAt) {
		return nil, errDown
	}
	switch grant {
	case grantS3Put:
		key, _ := input[fieldKey].(string)
		body, _ := input[fieldBody].(string)
		f.objects[key] = body
		return map[string]any{"etag": tag(body)}, nil
	case grantS3Get:
		key, _ := input[fieldKey].(string)
		return map[string]any{fieldContent: f.objects[key]}, nil
	case grantS3List:
		return f.list(input), nil
	}
	return nil, fmt.Errorf("no tool %s", grant)
}

func (f *s3Fake) list(input map[string]any) map[string]any {
	prefix, _ := input["prefix"].(string)
	var keys []string
	for key := range f.objects {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	from := 0
	if token, _ := input["continuation-token"].(string); token != "" {
		from, _ = strconv.Atoi(token)
	}
	to := min(len(keys), from+f.Page)
	var b strings.Builder
	b.WriteString(`<ListBucketResult><Name>b</Name>`)
	for _, key := range keys[from:to] {
		etag := strings.ReplaceAll(tag(f.objects[key]), `"`, "&quot;")
		fmt.Fprintf(&b, "<Contents><Key>%s</Key><ETag>%s</ETag></Contents>", key, etag)
	}
	fmt.Fprintf(&b, "<IsTruncated>%t</IsTruncated>", to < len(keys))
	if to < len(keys) {
		fmt.Fprintf(&b, "<NextContinuationToken>%d</NextContinuationToken>", to)
	}
	b.WriteString("</ListBucketResult>")
	return map[string]any{fieldContent: b.String(), "mediaType": "application/xml"}
}

func (f *s3Fake) Keys() []string {
	keys := make([]string, 0, len(f.objects))
	for key := range f.objects {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

type driveFile struct {
	ID, Name, Parent, Text string
	Version                int
}

type driveFake struct {
	mu    sync.Mutex
	files []*driveFile
	Page  int
}

func newDrive() *driveFake { return &driveFake{Page: 2} }

func (f *driveFake) byID(id string) *driveFile {
	for _, file := range f.files {
		if file.ID == id {
			return file
		}
	}
	return nil
}

func (f *driveFake) Call(_ context.Context, grant string, input map[string]any) (any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch grant {
	case "drive/create-file":
		file := &driveFile{ID: "id" + strconv.Itoa(len(f.files)), Version: 1}
		file.Name, _ = input[fieldName].(string)
		file.Parent, _ = input["parent"].(string)
		file.Text, _ = input[fieldBody].(string)
		f.files = append(f.files, file)
		return map[string]any{"id": file.ID, fieldVersion: strconv.Itoa(file.Version)}, nil
	case "drive/update-file":
		file := f.byID(input["fileId"].(string))
		file.Text, _ = input[fieldBody].(string)
		file.Version++
		return map[string]any{"id": file.ID, fieldVersion: strconv.Itoa(file.Version)}, nil
	case "drive/download-file":
		return map[string]any{fieldContent: f.byID(input["fileId"].(string)).Text}, nil
	case "drive/list-files":
		return f.list(input), nil
	}
	return nil, fmt.Errorf("no tool %s", grant)
}

func (f *driveFake) list(input map[string]any) map[string]any {
	q, _ := input["q"].(string)
	var inFolder []any
	for _, file := range f.files {
		if strings.HasPrefix(q, "'"+file.Parent+"' in parents") {
			inFolder = append(inFolder,
				map[string]any{"id": file.ID, fieldName: file.Name, fieldVersion: strconv.Itoa(file.Version)})
		}
	}
	inFolder = append(inFolder,
		map[string]any{"id": "", fieldName: "skipped.json"}, map[string]any{"id": "x", fieldName: "notes.txt"})
	from := 0
	if token, _ := input["pageToken"].(string); token != "" {
		from, _ = strconv.Atoi(token)
	}
	to := min(len(inFolder), from+f.Page)
	answer := map[string]any{"files": inFolder[from:to]}
	if to < len(inFolder) {
		answer["nextPageToken"] = strconv.Itoa(to)
	}
	return answer
}
