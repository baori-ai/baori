package driver_test

import (
	"bytes"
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

// database refuses the denied action as RDS does, and answers DescribeDBClusters for the fake: every cluster is there,
// available, with its ARN and a secret RDS named for it, rds!cluster- and an id of its own.
func (f *fakeAWS) database(operation string, _ *http.Request, _ map[string]any, body []byte) (int, any, bool) {
	if operation == f.denied {
		return http.StatusForbidden, `<ErrorResponse><Error><Code>AccessDenied</Code></Error></ErrorResponse>`, true
	}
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
