package sqlstore_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

const (
	rereadSet = "policies"
	fromModel = "openai:text-embedding-3-small"
	toModel   = "openai:text-embedding-3-large"
)

func planOf(to string) store.ReRead {
	return store.ReRead{Set: rereadSet, From: fromModel, To: to, Copy: store.ReReadCopy(rereadSet, to)}
}

func storedIn(t *testing.T, k *sqlstore.Knowledge, set, model string) {
	t.Helper()
	document := refundDocument()
	document.Set, document.Model, document.Vectors = set, model, [][]float64{{1, 0, 0}}
	if _, _, err := k.StoreDocument(context.Background(), "t", document); err != nil {
		t.Fatalf("storing in %s: %v", set, err)
	}
}

func documentsIn(t *testing.T, k *sqlstore.Knowledge, set string) int {
	t.Helper()
	counted, err := k.Count(context.Background(), wire.Scope{Tenant: "t", Set: set})
	if err != nil {
		t.Fatal(err)
	}
	return counted.Documents
}

func check(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Fatalf(format, args...)
	}
}

func planned(t *testing.T, k *sqlstore.Knowledge, reRead store.ReRead) {
	t.Helper()
	check(t, k.PlanReRead(context.Background(), "t", reRead) == nil, "planning %+v failed", reRead)
}

func TestAC46OneReReadRowPerSetIsReplacedOnAFurtherChangeAndRemovedWhenTheSwitchCompletes(t *testing.T) {
	ctx := context.Background()
	k, _ := knowledgeWithHandle(t)
	storedIn(t, k, rereadSet, fromModel)
	first, second := planOf(toModel), planOf("mistral:mistral-embed")
	planned(t, k, first)
	planned(t, k, first)
	storedIn(t, k, first.Copy, toModel)
	planned(t, k, second)
	held, found, err := k.ReReadOf(ctx, "t", rereadSet)
	check(t, err == nil, "reading the plan: %v", err)
	check(t, found, "a further change left no plan")
	check(t, held == second, "a further change left %+v", held)
	check(t, documentsIn(t, k, first.Copy) == 0, "the old copy outlived the further change")
	storedIn(t, k, second.Copy, second.To)
	check(t, k.CompleteReRead(ctx, "t", rereadSet) == nil, "the switch failed")
	model, err := k.HeldModel(ctx, "t", rereadSet)
	check(t, err == nil, "held model: %v", err)
	check(t, model == second.To, "after the switch the set holds %q", model)
	check(t, documentsIn(t, k, rereadSet) == 1, "after the switch the set holds %d", documentsIn(t, k, rereadSet))
	check(t, documentsIn(t, k, second.Copy) == 0, "the copy outlived the switch")
	_, found, _ = k.ReReadOf(ctx, "t", rereadSet)
	check(t, !found, "the plan row outlived the switch")
	err = k.CompleteReRead(ctx, "t", rereadSet)
	check(t, errors.Is(err, store.ErrNoReRead), "completing an unplanned re-read gave %v", err)
	check(t, k.ForgetReRead(ctx, "t", rereadSet) == nil, "forgetting an unplanned re-read failed")
	planned(t, k, first)
	storedIn(t, k, first.Copy, first.To)
	check(t, k.ForgetReRead(ctx, "t", rereadSet) == nil, "forgetting a re-read failed")
	check(t, documentsIn(t, k, first.Copy) == 0, "a forgotten re-read kept its copy")
}

func TestAC47TheReReadVersionOnlyAddsATableAndItsWayDownDropsIt(t *testing.T) {
	for _, statement := range sqlstore.ReReadSteps() {
		if !strings.HasPrefix(statement, "CREATE TABLE IF NOT EXISTS knowledge_rereads ") {
			t.Errorf("version 7 does more than add a table: %s", statement)
		}
	}
	if down := sqlstore.ReReadDown(); len(down) != 1 || down[0] != "DROP TABLE IF EXISTS knowledge_rereads" {
		t.Errorf("the way down from version 7 is %v", down)
	}
}

func TestAC46AReReadChangeTheDatabaseRefusesChangesNothing(t *testing.T) {
	ctx := context.Background()
	for name, trigger := range map[string]string{
		"insert": `CREATE TRIGGER refuse BEFORE INSERT ON knowledge_rereads BEGIN SELECT RAISE(ABORT, 'no'); END`,
		"drop":   `CREATE TRIGGER refuse BEFORE DELETE ON knowledge_documents BEGIN SELECT RAISE(ABORT, 'no'); END`,
		"rename": `CREATE TRIGGER refuse BEFORE UPDATE ON knowledge_documents BEGIN SELECT RAISE(ABORT, 'no'); END`,
		"remove": `CREATE TRIGGER refuse BEFORE DELETE ON knowledge_rereads BEGIN SELECT RAISE(ABORT, 'no'); END`,
		"read":   `DROP TABLE knowledge_rereads`,
	} {
		k, db := knowledgeWithHandle(t)
		storedIn(t, k, rereadSet, fromModel)
		if name != "insert" && name != "read" {
			if err := k.PlanReRead(ctx, "t", planOf(toModel)); err != nil {
				t.Fatal(err)
			}
			storedIn(t, k, planOf(toModel).Copy, toModel)
		}
		breakWith(t, db, trigger)
		completed := k.CompleteReRead(ctx, "t", rereadSet)
		planned := k.PlanReRead(ctx, "t", planOf("mistral:mistral-embed"))
		_, _, read := k.ReReadOf(ctx, "t", rereadSet)
		if planned == nil && completed == nil && read == nil {
			t.Errorf("a refused %s changed the re-read without an error", name)
		}
		if held, _ := k.HeldModel(ctx, "t", rereadSet); held != fromModel {
			t.Errorf("a refused %s left the set holding %q", name, held)
		}
	}
}
