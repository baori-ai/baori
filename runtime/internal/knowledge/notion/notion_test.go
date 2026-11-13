package notion_test

import (
	"os"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/notion"
)

func TestFR33NotionBlocksAreReadAsMarkdownWithHeadingsOpeningPassages(t *testing.T) {
	recorded, err := os.ReadFile("testdata/notion-blocks.json")
	if err != nil {
		t.Fatal(err)
	}
	text, skip := knowledge.Readable("returns", notion.MediaBlocks, recorded)
	if skip != nil {
		t.Fatalf("want the blocks read, got %+v", skip)
	}
	want := "# Returns\n\nWorn shoes come back within thirty days.\n\n## Exceptions\n\n- Sale items\n\n" +
		"1. Ask for a label\n\n- Check the soles\n\nGift returns\n\n### Quoted\n\n> Keep the box.\n\nStore credit only.\n"
	if text != want {
		t.Fatalf("want the blocks as Markdown, got %q", text)
	}
	if strings.Contains(text, "box.png") {
		t.Fatal("an image block was read")
	}
}

func TestAC10NotionBlocksOfNoKindReadAndAListThatCannotBeReadAreCountedNotRead(t *testing.T) {
	only := `[{"type":"image","image":{}},{"type":"divider","divider":{}}]`
	_, skip := knowledge.Readable("pictures", notion.MediaBlocks, []byte(only))
	if skip == nil || !strings.Contains(skip.Reason, "2 blocks of other kinds") {
		t.Fatalf("want the page counted not read with its blocks counted, got %+v", skip)
	}
	if _, skip := knowledge.Readable("broken", notion.MediaBlocks, []byte(`{`)); skip == nil {
		t.Fatal("want a list that cannot be read counted not read")
	}
}
