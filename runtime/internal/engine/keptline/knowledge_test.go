package keptline_test

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/keptline"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

const (
	folder   = "knowledge/policies"
	setName  = "policies"
	question = "Can I get a refund on digital goods after 14 days?"
)

type downSearch struct {
	*fake.Driver
}

func (downSearch) SearchWords(context.Context, kwire.Search) ([]kwire.Passage, error) {
	return nil, errDown
}

func policies(about bool) *plan.Step {
	step := &plan.Step{
		ID: setName, Kind: plan.KindKnowledge, Set: setName, Verb: plan.VerbSearch, DataClass: "internal",
		Sources: []plan.KnowledgeSource{{Kind: plan.SourceFolder, Location: folder}, {
			Kind: plan.SourceConnection, Connection: "drive", Location: "Policies",
		}},
	}
	if about {
		step.SubjectKind = customer
	}
	return step
}

func shop() fstest.MapFS {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	return fstest.MapFS{folder + "/refunds.md": &fstest.MapFile{
		Data: []byte("# Refund policy\n\nDigital goods get a refund within 14 days.\n"), ModTime: at,
	}}
}

func asked() map[string]wire.MapResponse {
	return map[string]wire.MapResponse{
		wire.PartFor:   {Input: question},
		wire.PartAbout: {Input: c42, Reads: []string{"input.customerId"}},
	}
}

func searching(t *testing.T, step *plan.Step, given *answers, got *seen) keptline.Host {
	t.Helper()
	host := hostFor(step, granted(setName+":read"), given, got)
	host.Knowledge = &knowledgestep.Store{Driver: fake.New(), Name: fake.Name, Folders: shop()}
	return host
}

func TestASearchReadsItsFakesInSearchesAndReportsHowManyPassagesCameBack(t *testing.T) {
	got := &seen{}
	given := &answers{mapped: asked(), fake: map[string]any{"documents": map[string]any{
		"drive-1": "Store credit is given after 14 days.",
	}}}
	host := searching(t, policies(false), given, got)
	res := keptline.Knowledge(context.Background(), host)
	if res.Status != events.StatusDone || !res.Untrusted {
		t.Fatalf("search: %s %s", res.Status, res.Error)
	}
	last := len(got.names) - 1
	if got.names[last] != events.NameKnowledgeSearched || got.values[last]["step"] != host.Ref {
		t.Errorf("the events: %v", got.names)
	}
	if len(got.reports) != 1 || got.reports[0].Verb != "search" || got.reports[0].Passages == 0 ||
		got.reports[0].Question != question {
		t.Errorf("the report: %+v", got.reports)
	}
}

func TestASearchAboutASubjectHidesItsId(t *testing.T) {
	host := searching(t, policies(true), &answers{mapped: asked()}, &seen{})
	host.Knowledge.Key = newKey(t)
	if res := keptline.Knowledge(context.Background(), host); res.Status != events.StatusDone {
		t.Fatalf("search: %s", res.Error)
	}
	if text := host.Hidden.Text(c42); text == c42 {
		t.Errorf("the subject id is not hidden: %q", text)
	}
}

func TestASearchIsRefusedWithoutItsGrantOrWithFakesTheWorkerCannotGive(t *testing.T) {
	host := searching(t, policies(false), &answers{mapped: asked()}, &seen{})
	host.Plan = granted()
	failedWith(t, keptline.Knowledge(context.Background(), host), setName+":read")
	host = searching(t, policies(false), &answers{mapped: asked(), fakeErr: errDown}, &seen{})
	failedWith(t, keptline.Knowledge(context.Background(), host), errDown.Error())
}

func TestASearchFailsWhenTheWorkerCannotMapItsQuestionOrItsAbout(t *testing.T) {
	for _, part := range []string{wire.PartFor, wire.PartAbout} {
		given := &answers{mapped: asked(), mapErr: map[string]error{part: errDown}}
		host := searching(t, policies(true), given, &seen{})
		failedWith(t, keptline.Knowledge(context.Background(), host), errDown.Error())
	}
}

func TestAKnowledgeStoreThatDoesNotAnswerIsAWorkerNoAnswerAndAMissingStoreIsNot(t *testing.T) {
	host := searching(t, policies(false), &answers{mapped: asked()}, &seen{})
	host.Knowledge = &knowledgestep.Store{Driver: downSearch{fake.New()}}
	res := keptline.Knowledge(context.Background(), host)
	if !strings.Contains(res.Error, wire.ErrNoAnswer.Error()) {
		t.Errorf("a store that does not answer: %s", res.Error)
	}
	host.Knowledge = nil
	failedWith(t, keptline.Knowledge(context.Background(), host), knowledgestep.ErrNoStore.Error())
}
