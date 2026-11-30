package knowledge_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// These pin ruling D-01M8Q4MG60QATC79MPD1AZ1GT6 on the live path: a guard's connection source, read through its
// connection's tools, fails the sync when every source failed and nothing was read in, and stays partial otherwise.

const signedOut = "the sign-in was refused or has expired: connection drive in .baori/connections.json was refused"

func TestALiveSyncWhoseOnlyConnectionSourceFailedFailsNamingTheSource(t *testing.T) {
	set, source := pickedSet()
	set.Sources = []plan.KnowledgeSource{source}
	drive := &fakeDrive{pages: [][]string{{sizesFile}}, files: driveFiles(), failErr: errors.New(signedOut)}
	planned, err := knowledge.Plan(context.Background(), fake.New(), set,
		[]knowledge.Reader{connectionOf(source, driveAbility(), drive)}, nil)
	if err != nil {
		t.Fatalf("planning: %v", err)
	}
	applied, err := planned.Apply(context.Background(), fake.New(), nil)
	if !errors.Is(err, knowledge.ErrNoSourceRead) || !strings.Contains(err.Error(), drivePlace+" (connection drive: ") {
		t.Fatalf("applying gave %v: want the live sync failed naming the source and its connection", err)
	}
	if applied.Documents != 0 || applied.Removed != 0 {
		t.Fatalf("applied %+v: want nothing stored or removed", applied)
	}
}

func TestALiveSyncWhereTheConnectionSourceFailedButTheFolderWasReadStaysPartial(t *testing.T) {
	set, source := pickedSet()
	drive := &fakeDrive{pages: [][]string{{sizesFile}}, files: driveFiles(), failErr: errors.New(signedOut)}
	readers := []knowledge.Reader{
		knowledge.Folder{FS: syncFolder(nil), Source: set.Sources[0]},
		connectionOf(source, driveAbility(), drive),
	}
	planned, applied := syncWith(t, fake.New(), set, readers...)
	if applied.Outcome != knowledge.OutcomePartial || len(planned.Report.Failed) != 1 || applied.Documents == 0 {
		t.Fatalf("applied %+v, failed %v: want a partial live sync that read the folder in", applied, planned.Report.Failed)
	}
}
