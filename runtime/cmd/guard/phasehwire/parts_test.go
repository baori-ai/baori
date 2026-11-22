package phasehwire_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

func (g *guard) drop(t *testing.T, table string) {
	t.Helper()
	db, _, _ := g.store.TableParts()
	if _, err := db.ExecContext(context.Background(), `DROP TABLE `+table); err != nil {
		t.Fatal(err)
	}
}

func (g *guard) subjects() *subjects.Service {
	return &subjects.Service{Store: g.store, Memory: g.memory, Knowledge: g.know, Parts: g.w.Parts}
}

// TestAPartThatCannotBeReadFailsTheRequest finds subject:show and subject:erase failing, not answering short, when a
// part's table cannot be read or the picture's key cannot be derived.
func TestAPartThatCannotBeReadFailsTheRequest(t *testing.T) {
	asked := subjects.Asked{Kind: customer, ID: ana}
	for _, table := range []string{"learning_cases", "brain_keys", brainTouches, "brain_links"} {
		t.Run(table, func(t *testing.T) {
			g := wiredGuard(t)
			g.seedAna(t)
			if _, err := g.w.Picture().File(context.Background(), tenant, paid("deal_2", ana)); err != nil {
				t.Fatal(err)
			}
			g.drop(t, table)
			_, showErr := g.subjects().Show(context.Background(), asked)
			_, eraseErr := g.subjects().Erase(context.Background(), asked)
			if eraseErr == nil || (showErr == nil && table != brainTouches && table != "brain_links") {
				t.Fatalf("with %s gone show gave %v and erase %v", table, showErr, eraseErr)
			}
		})
	}
	t.Run("no memory key", func(t *testing.T) {
		g := wiredGuard(t, func(_ *guard, in *phasehwire.Inputs) { in.MemoryRoot = nil })
		if _, err := g.subjects().Show(context.Background(), asked); err == nil {
			t.Fatal("a picture with no key showed the subject")
		}
	})
}

// TestAPartAskedForNoIdFindsNothingOfThePicture shows and erases nothing of the picture when no id was asked, and
// files a happening outside a run with nothing told.
func TestAPartAskedForNoIdFindsNothingOfThePicture(t *testing.T) {
	g := wiredGuard(t, func(_ *guard, in *phasehwire.Inputs) { in.Tenant, in.Agents = "", nil })
	if _, err := g.w.Picture().File(context.Background(), tenant, signup("evt_9", ana)); err != nil {
		t.Fatal(err)
	}
	picture := g.w.Parts[2]
	shown, err := picture.Show(context.Background(), tenant, customer, "d")
	erased, eraseErr := picture.Erase(context.Background(), tenant, customer, "d")
	if err != nil || len(shown) != 0 || eraseErr != nil || erased != 0 {
		t.Fatalf("with no id asked the picture showed %v (%v) and erased %d (%v)", shown, err, erased, eraseErr)
	}
	if got := g.serve("GET", "/api/learning/counts", "", phasehwire.Mounting{}); got.Code != 200 {
		t.Fatalf("the counts with no agents answered %d", got.Code)
	}
}
