package knowledge_test

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const shopFolder = "knowledge/faq"

func faqSet() *plan.Step {
	return &plan.Step{
		Set: policiesSet, DataClass: public,
		Sources: []plan.KnowledgeSource{{Kind: plan.SourceFolder, Location: shopFolder, DataClass: internal}},
	}
}

func faqFiles() fstest.MapFS {
	file := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text), ModTime: changed()} }
	return fstest.MapFS{
		shopFolder + "/gift-cards.md": file("Gift cards never expire.\r\n"),
		shopFolder + "/staff.md": file("---\r\ntitle: Staff\r\ndataClass: \"personal\"\r\n---\r\n" +
			"# Staff\n\nAnn runs refunds.\n"),
		shopFolder + "/plain.md":  file("---\ntitle: Plain\n---\nNo class stated.\n"),
		shopFolder + "/broken.md": file("---\ndataClass: secret\nno closing line\n"),
	}
}

func readIn(t *testing.T, driver wire.Driver, files fstest.MapFS) knowledge.Synced {
	t.Helper()
	synced, err := knowledge.ReadFolders(context.Background(), driver, files, faqSet())
	if err != nil {
		t.Fatalf("reading in: %v", err)
	}
	return synced
}

func TestKnowledgeAFolderIsReadInWithItsClassesTitlesAndCounts(t *testing.T) {
	driver := fake.New()
	synced := readIn(t, driver, faqFiles())
	if synced.Documents != 4 || synced.Passages != 4 || synced.Removed != 0 {
		t.Fatalf("got %+v", synced)
	}
	classes := map[string]string{}
	found, _ := driver.SearchWords(context.Background(), wire.Search{
		Tenant: knowledge.Tenant, Set: policiesSet,
		Words: "gift ann class closing",
	})
	for _, each := range found {
		classes[each.Address] = each.DataClass
	}
	want := map[string]string{
		"gift cards": internal, "Staff": personal, "plain": internal, "broken": internal,
	}
	for address, class := range want {
		if classes[address] != class {
			t.Fatalf("got classes %v, want %v", classes, want)
		}
	}
}

type failing struct {
	*fake.Driver
	store, list, drop bool
}

func (f failing) StoreDocument(ctx context.Context, tenant string, doc wire.Document) (int, int, error) {
	if f.store {
		return 0, 0, errDown
	}
	return f.Driver.StoreDocument(ctx, tenant, doc)
}

func (f failing) ListDocuments(ctx context.Context, scope wire.Scope) ([]wire.DocumentRef, error) {
	if f.list {
		return nil, errDown
	}
	return f.Driver.ListDocuments(ctx, scope)
}

func (f failing) DeleteDocument(ctx context.Context, scope wire.Scope, doc string) (int, error) {
	if f.drop {
		return 0, errDown
	}
	return f.Driver.DeleteDocument(ctx, scope, doc)
}

func TestKnowledgeReadingInFailsWhenTheStoreOrTheFolderDoes(t *testing.T) {
	for _, driver := range []failing{
		{Driver: fake.New(), store: true}, {Driver: fake.New(), list: true}, {Driver: fake.New(), drop: true},
	} {
		readIn(t, driver.Driver, faqFiles())
		files := faqFiles()
		delete(files, shopFolder+"/plain.md")
		if _, err := knowledge.ReadFolders(context.Background(), driver, files, faqSet()); !errors.Is(err, errDown) {
			t.Fatalf("%+v gave %v", driver, err)
		}
	}
	looser := faqSet()
	looser.Sources[0].DataClass = public
	looser.DataClass = personal
	if _, err := knowledge.ReadFolders(context.Background(), fake.New(), faqFiles(), looser); !errors.Is(err,
		knowledge.ErrLooser) {
		t.Fatalf("a looser source gave %v", err)
	}
	if _, err := knowledge.ReadFolders(context.Background(), fake.New(), fstest.MapFS{}, faqSet()); err == nil {
		t.Fatal("a missing folder was read")
	}
}

func brokenFolder() fstest.MapFS {
	files := faqFiles()
	files[shopFolder+"/bad.md"] = &fstest.MapFile{Data: []byte{0xff, 0xfe, 0xfd}, ModTime: changed()}
	return files
}

func TestAC1701AFolderFileThatIsNotUTF8IsListedAsNotRead(t *testing.T) {
	folder := knowledge.Folder{FS: brokenFolder(), Source: faqSet().Sources[0]}
	listing, err := folder.Read(context.Background(), faqSet())
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.NotRead) != 1 || listing.NotRead[0].Name != shopFolder+"/bad.md" ||
		listing.NotRead[0].Reason != "not text in UTF-8" || len(listing.Refused) != 0 || len(listing.Docs) != 4 {
		t.Fatalf("got notRead %+v refused %+v docs %d", listing.NotRead, listing.Refused, len(listing.Docs))
	}
}

func TestAC1702AFolderFileThatIsNotUTF8MakesNoDocument(t *testing.T) {
	synced := readIn(t, fake.New(), brokenFolder())
	if synced.Documents != 4 {
		t.Fatalf("want the 4 text files only, got %+v", synced)
	}
}

// AC-10: a file of several passages that is gone from a folder counts as one document.
func TestAC10AGoneFileOfSeveralPassagesIsRemovedAsOneDocument(t *testing.T) {
	driver, files := fake.New(), faqFiles()
	files[shopFolder+"/long.md"] = &fstest.MapFile{Data: []byte("# Long\n\n## One\n\nA.\n\n## Two\n\nB.\n")}
	if with := readIn(t, driver, files); with.Documents != 5 || with.Passages < 6 {
		t.Fatalf("the long file was not cut in parts: %+v", with)
	}
	delete(files, shopFolder+"/long.md")
	if without := readIn(t, driver, files); without.Removed != 1 {
		t.Errorf("one gone file counted as %d removed documents", without.Removed)
	}
}
