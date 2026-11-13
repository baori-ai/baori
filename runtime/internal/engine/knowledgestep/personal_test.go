package knowledgestep_test

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
)

func TestAC20ReadingASetInCountsDocumentsThatLookPersonalNeverTheirValues(t *testing.T) {
	folders := shop()
	folders[folder+"/staff.md"] = &fstest.MapFile{Data: []byte("# Staff\n\nWrite to anna@acme.example for returns.\n")}
	outcome := search(t, &knowledgestep.Store{Driver: fake.New(), Name: fake.Name, Folders: folders})
	if outcome.Synced["possiblyPersonal"] != 1 {
		t.Fatalf("the read-in said %v", outcome.Synced)
	}
	for _, value := range outcome.Synced {
		if text, ok := value.(string); ok && strings.Contains(text, "anna@") {
			t.Fatalf("the read-in carries the value: %v", outcome.Synced)
		}
	}
	personal := policies()
	personal.DataClass = "personal"
	marked, err := knowledgestep.Run(context.Background(), &knowledgestep.Store{
		Driver: fake.New(), Name: fake.Name, Folders: folders,
	}, knowledgestep.Line{Step: personal, Question: question})
	if err != nil || marked.Synced["possiblyPersonal"] != nil {
		t.Fatalf("a set marked personal said %v (%v)", marked.Synced, err)
	}
}
