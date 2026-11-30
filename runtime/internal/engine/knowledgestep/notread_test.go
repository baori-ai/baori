package knowledgestep_test

import (
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
)

// @obligation AC-23
func TestAC23AFolderReadInCountsItsWordAndPDFFilesAsNotRead(t *testing.T) {
	folders := shop()
	folders[folder+"/rota.docx"] = &fstest.MapFile{Data: []byte("PK")}
	folders[folder+"/supplier.pdf"] = &fstest.MapFile{Data: []byte("%PDF-1.7")}
	outcome := search(t, &knowledgestep.Store{Driver: fake.New(), Name: fake.Name, Folders: folders})
	if outcome.Synced["notRead"] != 3 {
		t.Fatalf("the read-in said %v, want the image, the Word and the PDF file counted not read", outcome.Synced)
	}
}

func TestAFolderReadInWithOnlyMarkdownAndTextNamesNoNotReadCount(t *testing.T) {
	folders := shop()
	delete(folders, folder+"/logo.png")
	outcome := search(t, &knowledgestep.Store{Driver: fake.New(), Name: fake.Name, Folders: folders})
	if _, counted := outcome.Synced["notRead"]; counted || outcome.Synced == nil {
		t.Fatalf("the read-in said %v", outcome.Synced)
	}
}
