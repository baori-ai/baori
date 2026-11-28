package phasehwire_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/subjects"
	"github.com/baori-ai/baori/runtime/internal/testenv"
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

// TestAC26HeldTestMessagesAreRegisteredAndErasedForTheAskedSubject registers the held messages under BAORI_HELD_DIR
// with the subject erase when a memory key opens them, shows and erases only the asked person's, and registers nothing
// with no key or no folder.
func TestAC26HeldTestMessagesAreRegisteredAndErasedForTheAskedSubject(t *testing.T) {
	dir, root := t.TempDir(), bytes.Repeat([]byte{7}, 32)
	cases := []struct {
		name     string
		settings map[string]string
		want     []string
	}{
		{"no folder", map[string]string{memory.KeyEnv: hex.EncodeToString(root)}, nil},
		{"no key", map[string]string{"BAORI_HELD_DIR": dir}, nil},
		{"folder and key", map[string]string{
			"BAORI_HELD_DIR": dir, memory.KeyEnv: hex.EncodeToString(root),
			memory.PreviousKeyEnv: hex.EncodeToString(bytes.Repeat([]byte{8}, 32)),
		}, []string{phasehwire.HeldMessagesPart}},
	}
	t.Cleanup(func() { subjects.Unregister(phasehwire.HeldMessagesPart) })
	for _, c := range cases {
		if got := phasehwire.RegisterServerStores(func(name string) string { return c.settings[name] }); !slices.Equal(
			got, c.want) {
			t.Fatalf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	store := heldFor(t, dir, root)
	g := wiredGuard(t)
	shown, err := g.subjects().Show(context.Background(), subjects.Asked{Kind: customer, ID: ana})
	if err != nil || len(shown.Parts[phasehwire.HeldMessagesPart]) != 1 {
		t.Fatalf("show gave %+v (%v)", shown.Parts, err)
	}
	erased, err := g.subjects().Erase(context.Background(), subjects.Asked{Kind: customer, ID: ana})
	if err != nil || erased.Parts[phasehwire.HeldMessagesPart] != 1 || len(store.List()) != 1 {
		t.Fatalf("the erase gave %+v (%v), kept %d", erased.Parts, err, len(store.List()))
	}
}

// heldFor is a held store under root with one message for ana and one for another person.
func heldFor(t *testing.T, dir string, root []byte) *testenv.Store {
	t.Helper()
	store, err := testenv.NewStore(dir, root, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{ana, "bo@example.com"} {
		if _, err := store.Put(testenv.Held{Recipients: []string{to}, Message: []byte(`{}`)}); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

// TestTheHeldPartAskedForNoIDFindsNothing shows and erases no held message when no id was asked.
func TestTheHeldPartAskedForNoIDFindsNothing(t *testing.T) {
	part := phasehwire.HeldPart{Stores: []*testenv.Store{heldFor(t, t.TempDir(), bytes.Repeat([]byte{7}, 32))}}
	if shown, err := part.Show(context.Background(), tenant, customer, "d"); err != nil || len(shown) != 0 {
		t.Fatalf("with no id asked the part showed %v (%v)", shown, err)
	}
	if erased, err := part.Erase(context.Background(), tenant, customer, "d"); err != nil || erased != 0 {
		t.Fatalf("with no id asked the part erased %d (%v)", erased, err)
	}
}
