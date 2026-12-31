package driver_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/logs"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/secrets"
)

// @obligation AC-30
// TestAC30AStagingRoleCanNeverReadProduction reads each environment's role policy: every resource it names belongs
// to that environment, none to the other, and it holds no wildcard over another environment's resources. Listing the
// names of secrets is the one right on every resource, as AWS scopes it to none.
//
//nolint:gocognit,gocyclo // one scenario, read top to bottom
func TestAC30AStagingRoleCanNeverReadProduction(t *testing.T) {
	fake := newFakeAWS(t)
	_, refs, err := attachedPair(t, fake, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, ref := range refs {
		other := refs[map[string]string{staging: envName, envName: staging}[name]]
		document := fake.policies[ref.ID+"-role"]
		var policy struct {
			Statement []struct {
				Resource []string `json:"Resource"`
			} `json:"Statement"`
		}
		if err := json.Unmarshal([]byte(document), &policy); err != nil || len(policy.Statement) == 0 {
			t.Fatalf("AC-30 %s's role policy %q: %v", name, document, err)
		}
		list := `"Action":["secretsmanager:ListSecrets"],"Resource":["*"]`
		if strings.Contains(document, other.ID) || strings.Count(document, `"*"`) != strings.Count(document, list) ||
			strings.Contains(document, "baori-*") {
			t.Fatalf("AC-30 %s's role reaches beyond itself: %s", name, document)
		}
		for _, statement := range policy.Statement {
			for _, resource := range statement.Resource {
				own := resource == "*" || strings.Contains(resource, strings.ReplaceAll(ref.ID, "--", "-")) ||
					strings.Contains(resource, "rds!cluster-") || strings.HasSuffix(resource, ":role/baori-scheduler-"+region)
				if !own {
					t.Fatalf("AC-30 %s's role names %s", name, resource)
				}
			}
		}
		if !strings.Contains(document, "secretsmanager:ResourceTag/aws:rds:primaryDBClusterArn") ||
			!strings.Contains(document, "cluster:"+clusterOf(ref)) {
			t.Fatalf("AC-30 %s's role reads an RDS secret not its own: %s", name, document)
		}
	}
}

// @obligation AC-30
// TestAC30EachFunctionReachesItsOwnRunDatabaseAndNoOther attaches staging and production and reads each function's
// settings: its own cluster ARN and the ARN of the secret RDS named for that cluster, read back from
// DescribeDBClusters, and the database name, never the other environment's ARNs and never a secret value.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC30EachFunctionReachesItsOwnRunDatabaseAndNoOther(t *testing.T) {
	fake := newFakeAWS(t)
	h, refs, err := attachedPair(t, fake, nil)
	if err != nil {
		t.Fatal(err)
	}
	held := h.recorder.base.(*databases)
	settingsOf := func(ref drivers.EnvironmentRef) map[string]any {
		environment, _ := fake.functions[ref.ID].config["Environment"].(map[string]any)
		variables, _ := environment["Variables"].(map[string]any)
		return variables
	}
	for name, ref := range refs {
		other := refs[map[string]string{staging: envName, envName: staging}[name]]
		settings := settingsOf(ref)
		held.mu.Lock()
		own, others := held.secrets[clusterOf(ref)], held.secrets[clusterOf(other)]
		held.mu.Unlock()
		if settings[driver.SettingRunDatabaseARN] != "arn:aws:rds:"+region+":"+account+":cluster:"+clusterOf(ref) ||
			settings[driver.SettingRunDatabaseSecretARN] != own || own == "" || own == others ||
			settings[driver.SettingRunDatabaseName] != "baori" {
			t.Fatalf("AC-30 %s's function settings are %v, want its cluster and the secret %s", name, settings, own)
		}
		text, _ := json.Marshal(settings)
		if strings.Contains(string(text), clusterOf(other)) || strings.Contains(string(text), others) ||
			strings.Contains(string(text), memoryKey) {
			t.Fatalf("AC-30 %s's function settings reach beyond itself or hold a secret value: %s", name, text)
		}
	}
	if sent := order(h); slices.Index(sent, "DescribeDBClusters") > slices.Index(sent, "CreateFunction") {
		t.Fatalf("AC-30 the run database was read back after the function was made: %v", sent)
	}
}

// @obligation AC-31
// TestAC31TheMemoryKeyNeverLeavesTheGateButIntoItsSecret attaches, then fails an attach at every later step: the key
// is sent only in its own CreateSecret, and never appears in the reference, the resources, an error or any other call.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC31TheMemoryKeyNeverLeavesTheGateButIntoItsSecret(t *testing.T) {
	fake := newFakeAWS(t)
	h, refs, err := attachedPair(t, fake, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, keys := h.recorder.outputs()
	for _, one := range out {
		if strings.Contains(one, memoryKey) {
			t.Fatalf("AC-31 the memory key left in %s", one)
		}
	}
	if len(keys) != 2 || keys[0] != memoryKey {
		t.Fatalf("AC-31 %d CreateSecret calls held the key", len(keys))
	}
	for _, ref := range refs {
		resources, _ := driver.Resources(ref)
		text, _ := json.Marshal(map[string]any{"ref": ref, "resources": resources})
		if strings.Contains(string(text), memoryKey) || strings.Contains(string(text), "arn:") {
			t.Fatalf("AC-31 the answer holds a key or an ARN: %s", text)
		}
	}
	for _, step := range []string{opCluster, "CreateQueue", opCreateGroup, opCreateSecret, "CreateRole"} {
		failing := newFakeAWS(t)
		failing.answers[step] = []int{http.StatusForbidden}
		_, _, err := attachedPair(t, failing, nil)
		if err == nil || strings.Contains(err.Error(), memoryKey) {
			t.Fatalf("AC-31 a refused %s gave %v", step, err)
		}
	}
}

// @obligation AC-34
// TestAC34ARerunAttachMakesNothingTwiceAndKeepsTheMemoryKey attaches twice and after a step failed: no role, secret,
// schedule group or API is made twice, the memory key is made once and never sent again, and a re-run finishes the
// parts a failed attach left missing. Each run asks for each role again and finds it there: the two location
// roles and the environment roles the run reached.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC34ARerunAttachMakesNothingTwiceAndKeepsTheMemoryKey(t *testing.T) {
	fake := newFakeAWS(t)
	fake.answers["CreateQueue"] = []int{http.StatusForbidden}
	h, _, err := attachedPair(t, fake, nil)
	if err == nil || len(sentFor(h, "CreateFunction")) != 0 {
		t.Fatalf("AC-34 a refused queue did not stop the attach before the function: %v", err)
	}
	again, refs, err := attachedPair(t, fake, nil)
	if err != nil || len(refs) != 2 {
		t.Fatalf("AC-34 the re-run did not finish: %v", err)
	}
	if _, _, err := attachedPair(t, fake, nil); err != nil {
		t.Fatalf("AC-34 a third attach failed: %v", err)
	}
	if len(fake.secrets) != 2 || fake.calls[opCreateSecret] != 2 || len(fake.apis) != 4 || len(fake.functions) != 2 {
		t.Fatalf("AC-34 the re-runs made %d secrets in %d creates, %d APIs and %d functions", len(fake.secrets),
			fake.calls[opCreateSecret], len(fake.apis), len(fake.functions))
	}
	if len(fake.roles) != 4 || fake.calls["CreateRole"] != (2+1)+(2+2)+(2+2) {
		t.Fatalf("AC-34 the roles are %d after %d creates", len(fake.roles), fake.calls["CreateRole"])
	}
	if _, keys := again.recorder.outputs(); len(keys) != 1 {
		t.Fatalf("AC-34 the re-run sent the memory key %d times, want only the one staging never made", len(keys))
	}
}

// @obligation AC-37
// TestAC37LogGroupsHaveTheirRetentionBeforeTheFunctionExists proves each environment's log group is made and given
// 7 days in staging and 30 in production before its function is created, production as the gate's tag says, and a
// set value from the tag is used instead.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC37LogGroupsHaveTheirRetentionBeforeTheFunctionExists(t *testing.T) {
	fake := newFakeAWS(t)
	h, refs, err := attachedPair(t, fake, nil)
	if err != nil {
		t.Fatal(err)
	}
	sent := order(h)
	retention := slices.Index(sent, opRetention)
	if retention < 0 || retention > slices.Index(sent, "CreateFunction") ||
		slices.Index(sent, opCreateGroup) > retention {
		t.Fatalf("AC-37 the order was %v", sent)
	}
	puts := sentFor(h, opRetention)
	want := []string{
		`{"logGroupName":"/aws/lambda/` + refs[staging].ID + `","retentionInDays":7}`,
		`{"logGroupName":"/aws/lambda/` + refs[envName].ID + `","retentionInDays":30}`,
	}
	if !slices.Equal(puts, want) {
		t.Fatalf("AC-37 the retentions sent were %v, want %v", puts, want)
	}
	set, _, err := attachedPair(t, newFakeAWS(t), map[string]map[string]string{
		staging: {driver.TagLogRetentionDays: "14"}, envName: {driver.TagLogRetentionDays: "365"},
	})
	if err != nil || !strings.Contains(strings.Join(sentFor(set, opRetention), ","), `"retentionInDays":14`) ||
		!strings.Contains(strings.Join(sentFor(set, opRetention), ","), `"retentionInDays":365`) {
		t.Fatalf("AC-37 the set retentions were %v (%v)", sentFor(set, opRetention), err)
	}
	told, _, err := attachedPair(t, newFakeAWS(t), map[string]map[string]string{
		staging: {driver.TagProduction: yes}, envName: {driver.TagProduction: "false"},
	})
	if got := sentFor(told, opRetention); err != nil || !strings.Contains(got[0], `"retentionInDays":30`) ||
		!strings.Contains(got[1], `"retentionInDays":7`) {
		t.Fatalf("AC-37 the production tag was not followed: %v (%v)", got, err)
	}
	refused := newFakeAWS(t)
	bad, _, err := attachedPair(t, refused, map[string]map[string]string{
		staging: {driver.TagLogRetentionDays: "10"},
	})
	if !errors.Is(err, logs.ErrRetention) || len(sentFor(bad, opCreateSecret)) != 0 || len(refused.functions) != 0 {
		t.Fatalf("AC-37 a retention off the AWS list was not refused before any change: %v", err)
	}
}

// @obligation AC-32
// TestAC32TheDriverRefusesTheMemoryKeyDeleteWhileTheRunDatabaseExists asks the driver to delete each environment's
// memory key: refused while its cluster exists, deleting among them, and allowed with a recovery window once gone.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC32TheDriverRefusesTheMemoryKeyDeleteWhileTheRunDatabaseExists(t *testing.T) {
	fake := newFakeAWS(t)
	h, refs, err := attachedPair(t, fake, nil)
	if err != nil {
		t.Fatal(err)
	}
	held := h.recorder.base.(*databases)
	ref := refs[envName]
	for _, status := range []string{"available", "deleting"} {
		held.mu.Lock()
		held.status[clusterOf(ref)] = status
		held.mu.Unlock()
		err := h.driver.DeleteMemoryKey(context.Background(), ref, 0)
		if !errors.Is(err, secrets.ErrRunDatabase) || fake.calls["DeleteSecret"] != 0 {
			t.Fatalf("AC-32 a %s run database let the delete through: %v", status, err)
		}
	}
	held.mu.Lock()
	delete(held.status, clusterOf(ref))
	held.mu.Unlock()
	if err := h.driver.DeleteMemoryKey(context.Background(), ref, 31); !errors.Is(err,
		secrets.ErrRecoveryWindow) {
		t.Fatalf("AC-32 a 31 day window was not refused: %v", err)
	}
	if err := h.driver.DeleteMemoryKey(context.Background(), ref, 0); err != nil || fake.calls["DeleteSecret"] != 1 {
		t.Fatalf("AC-32 the allowed delete failed: %v", err)
	}
	deletes := sentFor(h, "DeleteSecret")
	if len(deletes) != 1 || !strings.Contains(deletes[0], `"RecoveryWindowInDays":30`) ||
		strings.Contains(deletes[0], "ForceDeleteWithoutRecovery") {
		t.Fatalf("AC-32 the delete sent %v", deletes)
	}
}
