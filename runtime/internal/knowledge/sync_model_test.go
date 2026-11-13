package knowledge_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

func TestAC31ASyncUnderAChangedModelIsRefusedAndKeepsTheVectorsOfOneModel(t *testing.T) {
	s, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	k := s.Knowledge(embedded.Name)
	d := &meaningful{Driver: k}
	counter := &embedCounter{}
	apply(t, d, planOf(t, d, policySet("internal"), syncFolder(nil)), counter.embed)
	changed := syncFolder(map[string]string{returnsMD: "# Returns\n\n## Worn shoes\n\nWorn once, back in 14 days.\n"})
	set := policySet("internal")
	set.Embedding = "mistral:mistral-embed"
	newer := pricing()
	newer.Model = set.Embedding
	planned, err := knowledge.Plan(context.Background(), d, set,
		[]knowledge.Reader{knowledge.Folder{FS: changed, Source: set.Sources[0]}}, newer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := planned.Apply(context.Background(), d, counter.embed); !errors.Is(err, sqlstore.ErrMixedVectors) {
		t.Fatalf("a sync under a changed model gave %v", err)
	}
	if held, err := k.HeldModel(context.Background(), knowledge.Tenant, policiesSet); err != nil ||
		held != pricing().Model {
		t.Fatalf("after the refused sync the set holds %q (%v)", held, err)
	}
}
