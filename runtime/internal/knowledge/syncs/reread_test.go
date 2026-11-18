package syncs_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

const (
	smallModel = "openai:text-embedding-3-small"
	largeModel = "openai:text-embedding-3-large"
	otherModel = "mistral:mistral-embed"
)

var errEmbedding = errors.New("the embedding model did not answer")

// meaningful is the embedded store's knowledge declared as searching by meaning, so a sync embeds and pins its model.
type meaningful struct{ *sqlstore.Knowledge }

func (m meaningful) Declare() wire.Declaration {
	declared := m.Knowledge.Declare()
	declared.Abilities.Meaning = true
	return declared
}

// rig is a sync service over an embedded store file that a test restarts, with an embedder that fails after a number
// of calls when asked to.
type rig struct {
	t       *testing.T
	path    string
	opened  *embedded.Store
	set     *plan.Step
	folders fstest.MapFS
	calls   int
	failAt  int
}

func rigOf(t *testing.T, documents int) *rig {
	t.Helper()
	folders := fstest.MapFS{}
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for n := range documents {
		folders[fmt.Sprintf("%s/doc%02d.md", folder, n)] = &fstest.MapFile{
			Data: fmt.Appendf(nil, "# Rule %d\n\nRule %d says items come back within 30 days.\n", n, n), ModTime: at,
		}
	}
	r := &rig{t: t, path: filepath.Join(t.TempDir(), "baori.db"), folders: folders, set: &plan.Step{
		ID: policiesName, Kind: plan.KindKnowledge, Set: policiesName, Verb: plan.VerbSearch, DataClass: "internal",
		Embedding: smallModel, Sources: []plan.KnowledgeSource{{Kind: plan.SourceFolder, Location: folder}},
	}}
	r.restart()
	t.Cleanup(func() { _ = r.opened.Close() })
	return r
}

func (r *rig) restart() {
	r.t.Helper()
	if r.opened != nil {
		_ = r.opened.Close()
	}
	opened, err := embedded.Open(context.Background(), r.path)
	if err != nil {
		r.t.Fatalf("opening the store: %v", err)
	}
	r.opened = opened
}

func (r *rig) knowledge() *sqlstore.Knowledge {
	return r.opened.Knowledge(embedded.Name)
}

func (r *rig) service() *syncs.Service {
	return &syncs.Service{
		Driver: meaningful{r.knowledge()}, Folders: r.folders, Audit: slog.New(slog.NewJSONHandler(io.Discard, nil)),
		Sets: func(name string) (*plan.Step, bool) { return r.set, name == policiesName },
		Pricing: func(set *plan.Step) *knowledge.Pricing {
			return &knowledge.Pricing{Model: set.Embedding, Dimensions: 3, Cost: func(tokens int) *events.Cost {
				return &events.Cost{TokensIn: tokens, Money: &plan.Money{Amount: float64(tokens) / 1e6, Currency: usd}}
			}}
		},
		Embed: func(*plan.Step) knowledge.Embedder { return r.embed },
	}
}

func (r *rig) embed(_ context.Context, texts []string) ([][]float64, *events.Cost, error) {
	r.calls++
	if r.failAt > 0 && r.calls >= r.failAt {
		return nil, nil, errEmbedding
	}
	vectors := make([][]float64, len(texts))
	for at := range texts {
		vectors[at] = []float64{1, 0, 0}
	}
	return vectors, &events.Cost{TokensIn: len(texts)}, nil
}

func (r *rig) sync(goAhead bool) (syncs.Planned, syncs.Applied, error) {
	r.t.Helper()
	s := r.service()
	planned, err := s.Plan(context.Background(), policiesName)
	if err != nil {
		r.t.Fatalf("plan: %v", err)
	}
	applied, err := s.Apply(context.Background(), policiesName, planned.Token, goAhead)
	return planned, applied, err
}

func (r *rig) reRead() (store.ReRead, bool) {
	r.t.Helper()
	held, found, err := r.knowledge().ReReadOf(context.Background(), knowledge.Tenant, policiesName)
	if err != nil {
		r.t.Fatalf("reading the planned re-read: %v", err)
	}
	return held, found
}

func (r *rig) documents(set string) int {
	r.t.Helper()
	counted, err := r.knowledge().Count(context.Background(), wire.Scope{Tenant: knowledge.Tenant, Set: set})
	if err != nil {
		r.t.Fatalf("count: %v", err)
	}
	return counted.Documents
}

func (r *rig) held() string {
	r.t.Helper()
	model, err := r.knowledge().HeldModel(context.Background(), knowledge.Tenant, policiesName)
	if err != nil {
		r.t.Fatalf("held model: %v", err)
	}
	return model
}

// want fails the test with the sentence when a condition does not hold.
func (r *rig) want(ok bool, format string, args ...any) {
	r.t.Helper()
	if !ok {
		r.t.Fatalf(format, args...)
	}
}

func (r *rig) synced(goAhead bool) (syncs.Planned, syncs.Applied) {
	r.t.Helper()
	planned, applied, err := r.sync(goAhead)
	r.want(err == nil, "the sync gave %v", err)
	return planned, applied
}

func plannedTo(planned syncs.Planned) string {
	if planned.ReRead == nil {
		return ""
	}
	return planned.ReRead.To
}

func (r *rig) wantPlanned(planned syncs.Planned, want store.ReRead) {
	r.t.Helper()
	r.want(planned.ReRead != nil, "a sync after a model change planned no re-read: %+v", planned)
	r.want(*planned.ReRead == want, "the re-read planned is %+v", planned.ReRead)
	r.want(len(planned.Report.New) == 3, "the re-read reads %v", planned.Report.New)
	r.want(planned.Report.Cost != nil, "the re-read shows no cost")
	r.want(planned.Report.Set == policiesName, "the report names %s", planned.Report.Set)
}

func TestTD01M7AQ8TP1SJ5C8BKCFR88X0NYAC46SyncPlansReReadOnModelChange(t *testing.T) {
	r := rigOf(t, 3)
	r.synced(true)
	r.want(r.held() == smallModel, "the first sync holds %q", r.held())
	r.set.Embedding = largeModel
	planned, err := r.service().Plan(context.Background(), policiesName)
	want := store.ReRead{Set: policiesName, From: smallModel, To: largeModel, Copy: policiesName + "@" + largeModel}
	r.want(err == nil, "plan: %v", err)
	r.wantPlanned(planned, want)
	r.restart()
	held, found := r.reRead()
	r.want(found, "after a restart the store holds no re-read")
	r.want(held == want, "after a restart the store holds %+v", held)
	r.set.Embedding = otherModel
	r.synced(false)
	held, _ = r.reRead()
	r.want(held.To == otherModel, "a further change left the plan to %s", held.To)
	r.want(r.documents(want.Copy) == 0, "the old copy keeps %d", r.documents(want.Copy))
	r.want(r.documents(held.Copy) == 3, "the new copy holds %d", r.documents(held.Copy))
	r.want(r.held() == smallModel, "a declined re-read switched to %q", r.held())
	_, applied := r.synced(true)
	r.want(applied.Switched, "the re-read did not switch: %+v", applied)
	r.want(r.held() == otherModel, "after the switch the set holds %q", r.held())
	r.want(r.documents(policiesName) == 3, "after the switch the set holds %d", r.documents(policiesName))
	r.want(r.documents(held.Copy) == 0, "the copy outlived the switch")
	_, found = r.reRead()
	r.want(!found, "the plan row outlived the switch")
	again, _ := r.synced(true)
	r.want(again.ReRead == nil, "a sync after the switch planned %+v", again.ReRead)
	r.want(again.Report.Unchanged == 3, "a sync after the switch reads %+v", again.Report)
}

func TestTD01M7AQ8TP1SJ5C8BKCFR88X0NYAC48ALargeReReadRunsInResumableBatchesAndTheOldVectorsServe(t *testing.T) {
	r := rigOf(t, 12)
	r.synced(true)
	r.set.Embedding, r.calls, r.failAt = largeModel, 0, 5
	copyName := store.ReReadCopy(policiesName, largeModel)
	_, _, err := r.sync(true)
	r.want(errors.Is(err, errEmbedding), "a re-read stopped midway gave %v", err)
	r.want(r.documents(copyName) == 4, "midway the copy holds %d", r.documents(copyName))
	r.want(r.documents(policiesName) == 12, "midway the set holds %d", r.documents(policiesName))
	r.want(r.held() == smallModel, "midway the set holds vectors of %q", r.held())
	r.restart()
	r.calls, r.failAt = 0, 0
	planned, applied := r.synced(true)
	r.want(len(planned.Report.New) == 8, "the resumed re-read reads %v", planned.Report.New)
	r.want(planned.Report.Unchanged == 4, "the resumed re-read keeps %d", planned.Report.Unchanged)
	r.want(r.calls == 8, "the resumed re-read made %d calls", r.calls)
	r.want(applied.Switched, "the resumed re-read did not switch: %+v", applied)
	r.want(r.documents(policiesName) == 12, "after the switch the set holds %d", r.documents(policiesName))
	r.want(r.documents(copyName) == 0, "the copy outlived the switch")
	r.want(r.held() == largeModel, "after the switch the set holds vectors of %q", r.held())
}

func TestTD01M7AQ8TP1SJ5C8BKCFR88X0NYAC46APinnedModelChangedBackForgetsThePlan(t *testing.T) {
	r := rigOf(t, 2)
	r.synced(true)
	r.set.Embedding = largeModel
	r.synced(false)
	r.set.Embedding = smallModel
	planned, _ := r.synced(true)
	_, found := r.reRead()
	r.want(!found, "a model changed back kept the plan row")
	r.want(planned.ReRead == nil, "a model changed back planned %+v", planned.ReRead)
	r.want(r.documents(store.ReReadCopy(policiesName, largeModel)) == 0, "a model changed back kept the copy")
}

// beforeReRead is the schema version before the knowledge re-read plans.
const beforeReRead = 6

func TestTD01M7AQ8TP1SJ5C8BKCFR88X0NYAC47ARollbackForgetsAPendingReReadAndTheNextSyncPlansItAgain(t *testing.T) {
	r := rigOf(t, 2)
	r.synced(true)
	r.set.Embedding = largeModel
	r.synced(false)
	for range r.opened.Current() - beforeReRead {
		r.want(r.opened.StepDown(context.Background()) == nil, "the step down failed")
	}
	_, _, err := r.knowledge().ReReadOf(context.Background(), knowledge.Tenant, policiesName)
	r.want(err != nil, "the plan table outlived the step down")
	r.restart()
	_, found := r.reRead()
	r.want(!found, "a re-read pending before the rollback came back")
	planned, applied := r.synced(true)
	r.want(plannedTo(planned) == largeModel, "the sync after the rollback planned %+v", planned.ReRead)
	r.want(applied.Switched, "the sync after the rollback did not switch: %+v", applied)
	r.want(r.held() == largeModel, "after the rollback and the sync the set holds %q", r.held())
}
