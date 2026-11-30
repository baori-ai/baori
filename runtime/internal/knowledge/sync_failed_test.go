package knowledge_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	policiesLibrary = "drive-policies"
	formsLibrary    = "drive-forms"
	withdrawnReason = "connection sharepoint: sharepoint/list-changes threw: Access denied: the library was withdrawn"
)

// withdrawnSource is a connection source whose access was withdrawn: every read fails with the connection's sentence.
type withdrawnSource struct{ name string }

func (w withdrawnSource) Name() string { return w.name }

func (withdrawnSource) Read(context.Context, *plan.Step) (knowledge.Listing, error) {
	return knowledge.Listing{}, errors.New(withdrawnReason)
}

// @obligation AC-26
func TestAC26ASyncWhoseEverySourceFailedFailsNamingTheConnectionAndKeepsWhatItHeld(t *testing.T) {
	d := fake.New()
	set := policySet("")
	apply(t, d, planOf(t, d, set, syncFolder(nil)), nil)
	planned, err := knowledge.Plan(context.Background(), d, set, []knowledge.Reader{
		withdrawnSource{policiesLibrary}, withdrawnSource{formsLibrary},
	}, nil)
	if err != nil {
		t.Fatalf("planning: %v", err)
	}
	applied, err := planned.Apply(context.Background(), d, nil)
	named := policiesLibrary + " (" + withdrawnReason + ")"
	if !errors.Is(err, knowledge.ErrNoSourceRead) || !strings.Contains(err.Error(), named) ||
		!strings.Contains(err.Error(), formsLibrary+" (connection sharepoint: ") {
		t.Fatalf("applying gave %v: want the sync failed naming each library and the sharepoint connection", err)
	}
	if applied.Documents != 0 || applied.Removed != 0 || found(t, d, "worn") == 0 {
		t.Fatalf("applied %+v: want nothing stored or removed and the kept documents still found", applied)
	}
}

// @obligation AC-26
func TestAC26ASyncWhereOnlySomeSourcesFailedStaysPartialAndReadsTheOthersIn(t *testing.T) {
	d := fake.New()
	set := policySet("")
	planned, err := knowledge.Plan(context.Background(), d, set, []knowledge.Reader{
		withdrawnSource{policiesLibrary}, knowledge.Folder{FS: syncFolder(nil), Source: set.Sources[0]},
	}, nil)
	if err != nil {
		t.Fatalf("planning: %v", err)
	}
	applied := apply(t, d, planned, nil)
	if applied.Outcome != knowledge.OutcomePartial || applied.Documents != 2 || len(planned.Report.Failed) != 1 {
		t.Fatalf("applied %+v, failed %v: want a partial sync that read the folder in", applied, planned.Report.Failed)
	}
}

func TestAResumedSyncWhoseOnlySourceFailedBeforeTheCheckpointFailsNamingIt(t *testing.T) {
	failed := knowledge.Done{Kind: knowledge.ItemFailed, Source: policiesLibrary}
	resumed := knowledge.Resumed(fake.New(), policySet(""), []knowledge.Reader{withdrawnSource{policiesLibrary}}, nil)
	_, err := resumed.ApplyFrom(context.Background(), nil, knowledge.Progress{
		Resume: &loop.Resume{Bookmark: "1|", Results: []loop.Result{{Key: "0#", Value: failed}}},
	})
	if !errors.Is(err, knowledge.ErrNoSourceRead) || !strings.Contains(err.Error(), ": "+policiesLibrary+"; ") {
		t.Fatalf("resuming gave %v: want the sync failed naming the library", err)
	}
}
