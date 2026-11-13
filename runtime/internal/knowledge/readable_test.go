package knowledge_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/notion"
)

func TestAC39AC10ReadableTypesAreTextMarkdownAndCSVAndEveryOtherTypeIsCountedNotRead(t *testing.T) {
	for media, want := range map[string]string{
		"text/plain; charset=utf-8": "Worn shoes come back.",
		"text/markdown":             "Worn shoes come back.",
	} {
		if text, skip := knowledge.Readable("returns", media, []byte(want)); skip != nil || text != want {
			t.Errorf("%s gave %q, %v", media, text, skip)
		}
	}
	text, skip := knowledge.Readable("sizes", "text/csv", []byte("size,eu\n\"9|10\",43\n"))
	if skip != nil || !strings.Contains(text, "| size | eu |") || !strings.Contains(text, `| 9\|10 | 43 |`) ||
		!strings.Contains(text, "| --- | --- |") {
		t.Errorf("the csv gave %q, %v", text, skip)
	}
}

func TestAC39AC10EveryOtherTypeABodyNotInUTF8AndOneOverTheLimitAreCountedNotRead(t *testing.T) {
	for media, body := range map[string]string{
		"application/pdf": "%PDF-1.7",
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document": "PK",
		"image/png":  "png",
		"not a type": "x",
		"text/plain": "\xff\xfe",
		"text/csv":   "a,\"b\n",
	} {
		if text, skip := knowledge.Readable("scan", media, []byte(body)); skip == nil || text != "" ||
			skip.Name != "scan" || strings.Contains(skip.Reason, body) {
			t.Errorf("%s was read: %q, %v", media, text, skip)
		}
	}
	if _, skip := knowledge.Readable("big", "text/plain", make([]byte, knowledge.MaxDocumentBytes+1)); skip == nil {
		t.Error("a body over the size limit was read")
	}
}

func TestAC39WorkspaceFilesAreExportedAsTheTypesTheDriveFindingAdmits(t *testing.T) {
	for native, want := range map[string]string{
		"application/vnd.google-apps.document":     knowledge.MediaMarkdown,
		"application/vnd.google-apps.presentation": knowledge.MediaText,
		"application/vnd.google-apps.spreadsheet":  knowledge.MediaCSV,
	} {
		if got, ok := knowledge.ExportOf(native); !ok || got != want {
			t.Errorf("%s exports as %q", native, got)
		}
	}
	if _, ok := knowledge.ExportOf("application/vnd.google-apps.drawing"); ok {
		t.Error("a drawing is exported")
	}
}

func TestAC10ANotionPageWithNoTextBlockOrABrokenListIsCountedNotRead(t *testing.T) {
	_, skip := knowledge.Readable("pictures", notion.MediaBlocks, []byte(`[{"type":"image","image":{}}]`))
	if skip == nil || !strings.Contains(skip.Reason, "1 blocks of other kinds") {
		t.Fatalf("want the page counted not read, got %+v", skip)
	}
	if _, skip := knowledge.Readable("broken", notion.MediaBlocks, []byte(`{`)); skip == nil {
		t.Fatal("want a broken list counted not read")
	}
}
