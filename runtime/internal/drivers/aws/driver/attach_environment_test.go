package driver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/logs"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/secrets"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

const (
	staging       = "staging"
	opCreateGroup = "CreateLogGroup"
	opRetention   = "PutRetentionPolicy"
	opCluster     = "CreateDBCluster"
	yes           = "true"
)

// databases answers DescribeDBClusters in front of the fake: a cluster named in status is there in that status, with
// its ARN and the ARN of the secret RDS named for it, any other is DBClusterNotFoundFault. A cluster the fake made is
// there as creating. Every other call goes on to the fake.
type databases struct {
	mu      sync.Mutex
	status  map[string]string
	secrets map[string]string
	next    http.RoundTripper
}

// rdsSecretOf is the secret RDS names for a cluster: rds!cluster- and an id of its own, never the cluster's name.
func (d *databases) rdsSecretOf(id string) string {
	if d.secrets == nil {
		d.secrets = map[string]string{}
	}
	if _, named := d.secrets[id]; !named {
		d.secrets[id] = "arn:aws:secretsmanager:" + region + ":" + account + ":secret:rds!cluster-" +
			strconv.Itoa(1000+len(d.secrets)) + "-a1b2c3"
	}
	return d.secrets[id]
}

// made keeps a cluster the fake made as creating, unless a test set its status.
func (d *databases) made(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, there := d.status[id]; !there {
		d.status[id] = "creating"
	}
}

func (d *databases) RoundTrip(request *http.Request) (*http.Response, error) {
	var body []byte
	if request.Body != nil {
		body, _ = io.ReadAll(request.Body)
		request.Body = io.NopCloser(bytes.NewReader(body))
	}
	form, _ := url.ParseQuery(string(body))
	id := form.Get("DBClusterIdentifier")
	if form.Get("Action") != "DescribeDBClusters" {
		answer, err := d.next.RoundTrip(request)
		if err == nil && answer.StatusCode == http.StatusOK && form.Get("Action") == opCluster {
			d.made(id)
		}
		return answer, err
	}
	d.mu.Lock()
	status, there := d.status[id]
	secret := d.rdsSecretOf(id)
	d.mu.Unlock()
	answer := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Request: request}
	text := describedCluster(id, status, secret)
	if !there {
		answer.StatusCode = http.StatusNotFound
		text = `<ErrorResponse><Error><Code>DBClusterNotFoundFault</Code></Error></ErrorResponse>`
	}
	answer.Body = io.NopCloser(strings.NewReader(text))
	return answer, nil
}

// database answers DescribeDBClusters for the fake: every cluster is there, available, with its ARN and a secret RDS
// named for it, rds!cluster- and an id of its own.
func (f *fakeAWS) database(operation string, _ *http.Request, _ map[string]any, body []byte) (int, any, bool) {
	if operation != "DescribeDBClusters" {
		return 0, nil, false
	}
	form, _ := url.ParseQuery(string(body))
	return http.StatusOK, describedCluster(form.Get("DBClusterIdentifier"), "available",
		"arn:aws:secretsmanager:"+region+":"+account+":secret:rds!cluster-"+f.id()+"-a1b2c3"), true
}

// describedCluster is the DescribeDBClusters answer for one cluster in one status with its RDS-named secret.
func describedCluster(id, status, secret string) string {
	return `<DescribeDBClustersResponse><DescribeDBClustersResult><DBClusters><DBCluster><DBClusterIdentifier>` +
		id + `</DBClusterIdentifier><DBClusterArn>arn:aws:rds:` + region + `:` + account + `:cluster:` + id +
		`</DBClusterArn><Status>` + status + `</Status><MasterUserSecret><SecretArn>` + secret +
		`</SecretArn><SecretStatus>creating</SecretStatus></MasterUserSecret></DBCluster>` +
		`</DBClusters></DescribeDBClustersResult></DescribeDBClustersResponse>`
}

// attachedPair creates one location and attaches staging and production to it, as a location request does.
func attachedPair(t *testing.T, fake *fakeAWS, tags map[string]map[string]string) (
	*harness, map[string]drivers.EnvironmentRef, error,
) {
	t.Helper()
	h := newHarness(t, fake.url, drivertest.NewSigner(t), scheduler.NewManualClock(noon()))
	h.recorder.base = &databases{status: map[string]string{}, next: http.DefaultTransport}
	location, err := h.driver.CreateLocation(t.Context(), drivers.Location{
		Account: account, Region: region, Tags: map[string]string{tagOwner: company},
	})
	if err != nil {
		return h, nil, err
	}
	refs := map[string]drivers.EnvironmentRef{}
	for _, name := range []string{staging, envName} {
		ref, err := h.driver.AttachEnvironment(t.Context(), location, drivers.Environment{
			Name: name, Company: company, Tags: tags[name],
		})
		if err != nil {
			return h, refs, err
		}
		refs[name] = ref
	}
	return h, refs, nil
}

// sentFor gives the forms of the Query calls and the JSON bodies of the JSON calls the driver sent for one operation.
func sentFor(h *harness, operation string) []string {
	h.recorder.mu.Lock()
	defer h.recorder.mu.Unlock()
	out := []string{}
	for _, one := range h.recorder.sent {
		if one.action == operation || strings.HasSuffix(one.target, "."+operation) {
			out = append(out, string(one.body))
		}
	}
	return out
}

// order gives where each operation was first sent, by its Query action, JSON target or REST path.
func order(h *harness) []string {
	h.recorder.mu.Lock()
	defer h.recorder.mu.Unlock()
	out := []string{}
	for _, one := range h.recorder.sent {
		name := one.action + one.target[strings.LastIndex(one.target, ".")+1:]
		if name == "" && strings.HasSuffix(one.path, "/functions") {
			name = "CreateFunction"
		}
		out = append(out, name)
	}
	return out
}

func clusterOf(ref drivers.EnvironmentRef) string {
	return strings.ReplaceAll(ref.ID, "--", "-") + "-run"
}

// @obligation AC-30
// TestAC30StagingAndProductionEachGetEveryPieceOfFR8 attaches staging and production at one location and reads what
// each was given: its own role under baori-boundary that the function runs as, its Aurora 16.3 Serverless v2 run
// database with the Data API, MinCapacity 0, a 300 s pause, deletion protection in production only and a writer, its
// front desk, bucket, secrets path, queue with a dead-letter queue, log group, front door and schedule group.
//
//nolint:gocognit,gocyclo,funlen // one scenario, read top to bottom
func TestAC30StagingAndProductionEachGetEveryPieceOfFR8(t *testing.T) {
	fake := newFakeAWS(t)
	h, refs, err := attachedPair(t, fake, nil)
	if err != nil {
		t.Fatalf("AC-30 attaching staging and production: %v", err)
	}
	clusters := sentFor(h, opCluster)
	if len(clusters) != 2 || len(sentFor(h, "CreateDBInstance")) != 2 {
		t.Fatalf("AC-30 %d clusters and %d writers were made", len(clusters), len(sentFor(h, "CreateDBInstance")))
	}
	for at, name := range []string{staging, envName} {
		ref := refs[name]
		role := ref.ID + "-role"
		if fake.boundaries[role] != driver.BoundaryARN(account) || fake.roles[role][driver.TagEnvironment] != ref.ID {
			t.Fatalf("AC-30 %s's role %s has boundary %q and tags %v", name, role, fake.boundaries[role], fake.roles[role])
		}
		if got := fake.functions[ref.ID].config["Role"]; got != "arn:aws:iam::"+account+":role/"+role {
			t.Fatalf("AC-30 %s's function runs as %v", name, got)
		}
		form, _ := url.ParseQuery(clusters[at])
		for key, want := range map[string]string{
			"DBClusterIdentifier": clusterOf(ref), "Engine": "aurora-postgresql", "EngineVersion": "16.3",
			"EnableHttpEndpoint": yes, "ManageMasterUserPassword": yes,
			"ServerlessV2ScalingConfiguration.MinCapacity":           "0",
			"ServerlessV2ScalingConfiguration.SecondsUntilAutoPause": "300",
			"DeletionProtection": map[string]string{staging: "false", envName: yes}[name],
		} {
			if form.Get(key) != want {
				t.Fatalf("AC-30 %s's cluster sent %s=%q, want %q", name, key, form.Get(key), want)
			}
		}
		if fake.secrets["baori/"+ref.ID+"/BAORI_MEMORY_KEY"] != memoryKey {
			t.Fatalf("AC-30 %s has no memory key under baori/%s", name, ref.ID)
		}
		if fake.groups[ref.ID] != 1 {
			t.Fatalf("AC-30 %s's schedule group was made %d times", name, fake.groups[ref.ID])
		}
		resources, err := driver.Resources(ref)
		if !slices.Equal(driver.Names(drivers.LocationRef{}, ref), resources) {
			t.Fatalf("AC-30 the namer and the resources differ for %s", name)
		}
		kinds := map[string]string{}
		for _, resource := range resources {
			kinds[resource.Kind] = resource.Name
		}
		if err != nil || kinds["queue"] != ref.ID+"-queue" || kinds["dead-letter-queue"] != ref.ID+"-dead" ||
			kinds["log-group"] != "/aws/lambda/"+ref.ID || kinds["run-database"] != clusterOf(ref) ||
			kinds["front-door"] == "" || kinds["front-desk"] == "" || kinds["bucket"] == "" ||
			kinds["secrets-path"] != "baori/"+ref.ID || kinds["execution-role"] != role {
			t.Fatalf("AC-30 %s's resources are %v (%v)", name, kinds, err)
		}
	}
	queues := strings.Join(sentFor(h, "CreateQueue"), "\n")
	for _, ref := range refs {
		if !strings.Contains(queues, ref.ID+"-queue") || !strings.Contains(queues, ref.ID+"-dead") {
			t.Fatalf("AC-30 the queues sent were %s", queues)
		}
	}
	if len(fake.apis) != 4 {
		t.Fatalf("AC-30 %d front doors and WebSocket APIs were made, want 2 each", len(fake.apis))
	}
}

// @obligation AC-30
// TestAC30AStagingRoleCanNeverReadProduction reads each environment's role policy: every resource it names belongs
// to that environment, none to the other, and it holds no wildcard over another environment's resources.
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
		if strings.Contains(document, other.ID) || strings.Contains(document, `"*"`) ||
			strings.Contains(document, "baori-*") {
			t.Fatalf("AC-30 %s's role reaches beyond itself: %s", name, document)
		}
		for _, statement := range policy.Statement {
			for _, resource := range statement.Resource {
				own := strings.Contains(resource, strings.ReplaceAll(ref.ID, "--", "-")) ||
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
