package homes_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire/homes"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

func aboutSubject(name, text, digest string) kwire.Document {
	doc := learned(policies, name, text, hooks.StateApproved)
	doc.SubjectKind, doc.SubjectDigest = "customer", digest
	return doc
}

// @obligation AC-25
// TestSubjectEraseReachesTheLearnedDocumentsOnAHome stores two learned documents about two customers on a Drive
// home; the homes part shows one customer's document by name and erases it, so the home keeps no text of it and a
// search answers only the other customer's.
func TestSubjectEraseReachesTheLearnedDocumentsOnAHome(t *testing.T) {
	d := &drive{files: map[string]string{}}
	given := deps(d)
	given.Usage.Knowledge = map[string]homes.Set{policies: {Home: docs, Folder: "folder-1"}}
	driver, err := homes.Wrap(searching{Driver: knowledgefake.New()}, given)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, doc := range []kwire.Document{
		aboutSubject("sara", "Sara's refund needs the order id.", "d-sara"),
		aboutSubject("omar", "Omar's refund needs the order id.", "d-omar"),
	} {
		if _, _, err := driver.StoreDocument(ctx, tenant, doc); err != nil {
			t.Fatal(err)
		}
	}
	checkPartErases(t, driver)
	if strings.Contains(d.files["sara.json"], "Sara") || !strings.Contains(d.files["omar.json"], "Omar") {
		t.Fatalf("the home holds %v after the erase", d.files)
	}
	found, err := driver.SearchWords(ctx, kwire.Search{Tenant: tenant, Set: policies, Words: "refund"})
	if err != nil || len(found) != 1 || !strings.Contains(found[0].Text, "Omar") {
		t.Fatalf("after the erase the search found %+v (%v)", found, err)
	}
}

// checkPartErases shows the one customer's document by set and name through the homes part, and erases it.
func checkPartErases(t *testing.T, driver kwire.Driver) {
	t.Helper()
	ctx := context.Background()
	part, found := homes.PartOf(driver)
	if !found || part.Name() != homes.HomesPart {
		t.Fatalf("the wrapped driver gave no homes part: %v", found)
	}
	shown, err := part.Show(ctx, tenant, "customer", "d-sara")
	if err != nil || len(shown) != 1 || shown[0]["document"] != "sara" || shown[0]["set"] != policies {
		t.Fatalf("the part shows %+v (%v)", shown, err)
	}
	if n, err := part.Erase(ctx, tenant, "customer", "d-sara"); err != nil || n != 1 {
		t.Fatalf("the erase gave %d (%v)", n, err)
	}
}

// @obligation AC-25
// TestTheHomesPartFailsWithItsHomeAndIsAbsentWithNoHome fails show and erase when the home does not answer, finds the
// part beside the re-reads of a store that keeps them, and none on a driver with no homed set.
func TestTheHomesPartFailsWithItsHomeAndIsAbsentWithNoHome(t *testing.T) {
	ctx := context.Background()
	broken := &drive{files: map[string]string{"x.json": "{}"}, broken: listFiles}
	driver, _ := homes.Wrap(knowledgefake.New(), deps(broken))
	part, _ := homes.PartOf(driver)
	if _, err := part.Show(ctx, tenant, "customer", "d"); !errors.Is(err, hooks.ErrHomeUnreachable) {
		t.Errorf("show over a broken home gave %v", err)
	}
	if _, err := part.Erase(ctx, tenant, "customer", "d"); !errors.Is(err, hooks.ErrHomeUnreachable) {
		t.Errorf("erase over a broken home gave %v", err)
	}
	if _, found := homes.PartOf(knowledgefake.New()); found {
		t.Error("a driver with no homed set has a homes part")
	}
	st, err := embedded.Open(ctx, filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	rereading, err := homes.Wrap(st.Knowledge(embedded.Name), deps(&drive{files: map[string]string{}}))
	if _, found := homes.PartOf(rereading); err != nil || !found {
		t.Errorf("a re-reading driver lost its homes part (%v)", err)
	}
}
