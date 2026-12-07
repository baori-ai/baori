package apply

import (
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// @obligation AC-70
// AC-70: a statement for another server or project is refused statement-audience-mismatch before anything is
// recorded, the refusal reaches observed state once, and a statement for this server then applies.
func TestAC70AStatementForAnotherServerIsRefusedAndShown(t *testing.T) {
	if egret.ErrStatementAudience.Code != chain.CodeStatementAudienceMismatch {
		t.Fatalf("code %q differs from the chain code", egret.ErrStatementAudience.Code)
	}
	f := newFixture(t)
	here := f.pipeline.Audience
	f.pipeline.Audience = egret.StatementAudience{Project: here.Project, Server: "server-2"}
	token := f.statement(f.doc, kid, 4)
	want := []string{"statement:" + chain.CodeStatementAudienceMismatch}
	if got := f.apply(egret.Reply{Statement: token}); !slices.Equal(got, want) {
		t.Fatalf("got %v, want the audience refusal", got)
	}
	if f.state().Statement != nil || f.pipeline.Observed() != nil {
		t.Fatal("a refused statement was recorded")
	}
	wantRefusal := ClassDocument + ":" + chain.CodeStatementAudienceMismatch
	if !slices.Equal(f.record.refusals, []string{wantRefusal}) || f.c9.Block().Statements != 1 {
		t.Fatalf("got refusals %v, want %q counted once", f.record.refusals, wantRefusal)
	}
	f.pipeline.Audience = here
	if got := f.apply(egret.Reply{Statement: f.statement(f.doc, kid, 5)}); !slices.Equal(got, applied) {
		t.Fatalf("got %v, want the statement for this server applied", got)
	}
}

// @obligation AC-70
// AC-70: a pipeline with no server in its audience refuses every statement, so a connector that forgot to name its
// server accepts none.
func TestAC70APipelineWithNoAudienceRefusesEveryStatement(t *testing.T) {
	f := newFixture(t)
	f.pipeline.Audience = egret.StatementAudience{}
	want := []string{"statement:" + chain.CodeStatementAudienceMismatch}
	if got := f.apply(egret.Reply{Statement: f.statement(f.doc, kid, 4)}); !slices.Equal(got, want) {
		t.Fatalf("got %v, want the audience refusal", got)
	}
	if f.state().Statement != nil {
		t.Fatal("a statement was recorded with no audience set")
	}
}

// @obligation AC-70
// AC-70: before a trust policy names a project, the pipeline's audience is this server alone, so a statement for this
// server applies; once a project is named, a statement for another project is refused and nothing is recorded.
func TestAC70WithNoPolicyAStatementForThisServerAppliesAndAPolicyAddsTheProject(t *testing.T) {
	f := newFixture(t)
	here := f.pipeline.Audience
	f.pipeline.Audience = egret.StatementAudience{Server: here.Server}
	if got := f.apply(egret.Reply{Statement: f.statement(f.doc, kid, 4)}); !slices.Equal(got, applied) {
		t.Fatalf("no policy: got %v, want the statement for this server applied", got)
	}
	f.pipeline.Audience = egret.StatementAudience{Project: "P-OTHER", Server: here.Server}
	want := []string{"statement:" + chain.CodeStatementAudienceMismatch}
	if got := f.apply(egret.Reply{Statement: f.statement(f.doc, kid, 5)}); !slices.Equal(got, want) {
		t.Fatalf("another project: got %v, want the audience refusal", got)
	}
	if f.state().Statement == nil || f.state().Statement.Sequence != 4 {
		t.Fatal("a statement for another project was recorded")
	}
}

// @obligation AC-70
// AC-70: a server with no name takes a statement addressed to its enrolled id, under the same project check; a
// statement for another id is refused, and an empty id adds nothing, so the audience still fails closed.
func TestAC70AStatementForTheEnrolledIDAppliesAndAnotherIDIsRefused(t *testing.T) {
	f := newFixture(t)
	here := f.pipeline.Audience
	want := []string{"statement:" + chain.CodeStatementAudienceMismatch}
	f.pipeline.Audience = egret.StatementAudience{Project: here.Project}
	if got := f.apply(egret.Reply{Statement: f.statement(f.doc, kid, 4)}); !slices.Equal(got, want) {
		t.Fatalf("no name and no id: got %v, want the audience refusal", got)
	}
	f.pipeline.ServerID = "server-2"
	if got := f.apply(egret.Reply{Statement: f.statement(f.doc, kid, 5)}); !slices.Equal(got, want) {
		t.Fatalf("another id: got %v, want the audience refusal", got)
	}
	f.pipeline.Audience = egret.StatementAudience{Project: "P-OTHER"}
	f.pipeline.ServerID = here.Server
	if got := f.apply(egret.Reply{Statement: f.statement(f.doc, kid, 6)}); !slices.Equal(got, want) {
		t.Fatalf("this id, another project: got %v, want the audience refusal", got)
	}
	if f.state().Statement != nil {
		t.Fatal("a refused statement was recorded")
	}
	f.pipeline.Audience = egret.StatementAudience{Project: here.Project, Server: "named.example"}
	if got := f.apply(egret.Reply{Statement: f.statement(f.doc, kid, 7)}); !slices.Equal(got, applied) {
		t.Fatalf("this id beside a name: got %v, want the statement applied", got)
	}
}
