package rds_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/rds"
)

const (
	accessDenied = "AccessDenied"
	describeCall = "DescribeDBClusters"
	createCall   = "CreateDBCluster"
)

// reply is what the guarded fake answers one action with instead of the fake RDS: an error code, or a raw body.
type reply struct {
	status int
	code   string
	body   string
}

// newGuarded is newRDS with some actions answered by replies, as a refusing, failing or malformed RDS answers them;
// every other action reaches the fake RDS.
func newGuarded(t *testing.T, replies map[string]reply) (*fakeRDS, rds.Client) {
	t.Helper()
	fake := &fakeRDS{clusters: map[string]url.Values{}, status: map[string]string{}, writers: map[string]url.Values{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		one, replied := replies[form.Get("Action")]
		if !replied {
			r.Body = io.NopCloser(bytes.NewReader(body))
			fake.ServeHTTP(w, r)
			return
		}
		fake.mu.Lock()
		fake.calls = append(fake.calls, form.Get("Action"))
		fake.mu.Unlock()
		if one.code != "" {
			fault(w, one.status, one.code)
			return
		}
		_, _ = w.Write([]byte(one.body))
	}))
	t.Cleanup(server.Close)
	return fake, rds.Client{Call: &call.Client{
		Settings: aws.Settings{Region: region, Endpoint: server.URL}, Host: rds.Service, Service: rds.Service,
		Credentials: func(string) string { return "x" }, Clock: noWait{},
		Retry: call.Retry{Jitter: func(time.Duration) time.Duration { return 0 }},
	}}
}

func TestARefusedCreateIsGivenBackAndNoWriterIsMade(t *testing.T) {
	fake, client := newGuarded(t, map[string]reply{
		createCall: {status: http.StatusBadRequest, code: "InvalidParameterCombination"},
	})
	err := client.Ensure(t.Context(), cluster(false))
	if !call.Is(err, "InvalidParameterCombination") || len(fake.writers) != 0 {
		t.Fatalf("a refused create gave %v with %d writers", err, len(fake.writers))
	}
	if got := strings.Join(fake.calls, ","); got != createCall {
		t.Fatalf("a refused create went on to %s", got)
	}
}

func TestAClusterThereThatCannotBeReadBackIsRefused(t *testing.T) {
	for _, one := range []struct {
		name  string
		reply reply
		want  func(error) bool
	}{
		{
			"refused",
			reply{status: http.StatusForbidden, code: accessDenied},
			func(err error) bool { return call.Is(err, accessDenied) },
		},
		{
			"gone since",
			reply{status: http.StatusNotFound, code: "DBClusterNotFoundFault"},
			func(err error) bool { return errors.Is(err, rds.ErrMissing) },
		},
		{
			"another cluster",
			reply{body: `<DescribeDBClustersResponse><DescribeDBClustersResult><DBClusters>` +
				`<DBCluster><DBClusterIdentifier>baori-other-run</DBClusterIdentifier></DBCluster></DBClusters>` +
				`</DescribeDBClustersResult></DescribeDBClustersResponse>`},
			func(err error) bool { return errors.Is(err, rds.ErrMissing) },
		},
	} {
		fake, client := newGuarded(t, map[string]reply{describeCall: one.reply})
		made := cluster(false)
		fake.clusters[made.ID], fake.status[made.ID] = url.Values{}, "available"
		if err := client.Ensure(t.Context(), made); !one.want(err) || len(fake.writers) != 0 {
			t.Fatalf("a cluster there read back %s gave %v with %d writers", one.name, err, len(fake.writers))
		}
	}
}

func TestAWriterThatIsRefusedFailsTheEnsureButKeepsTheCluster(t *testing.T) {
	fake, client := newGuarded(t, map[string]reply{
		"CreateDBInstance": {status: http.StatusBadRequest, code: "InsufficientDBInstanceCapacity"},
	})
	if err := client.Ensure(t.Context(), cluster(false)); !call.Is(err, "InsufficientDBInstanceCapacity") {
		t.Fatalf("a refused writer gave %v", err)
	}
	if len(fake.clusters) != 1 || len(fake.writers) != 0 {
		t.Fatalf("a refused writer left %d clusters and %d writers", len(fake.clusters), len(fake.writers))
	}
}

func TestDescribeAndReachGiveBackARefusalOrAMalformedAnswer(t *testing.T) {
	for _, one := range []reply{
		{status: http.StatusForbidden, code: accessDenied},
		{body: `<DescribeDBClustersResponse><DescribeDBClustersResult>`},
	} {
		_, client := newGuarded(t, map[string]reply{describeCall: one})
		if _, there, err := client.Describe(t.Context(), "baori-acme-run"); there || err == nil {
			t.Fatalf("Describe of %+v gave %v %v", one, there, err)
		}
		if _, err := client.Reach(t.Context(), "baori-acme-run"); err == nil || errors.Is(err, rds.ErrMissing) {
			t.Fatalf("Reach of %+v gave %v", one, err)
		}
		if there, err := client.Exists(t.Context(), "baori-acme-run"); there || err == nil {
			t.Fatalf("Exists of %+v gave %v %v", one, there, err)
		}
	}
}

func TestAnEmptyDescribeAnswerIsAClusterNotThere(t *testing.T) {
	_, client := newGuarded(t, map[string]reply{describeCall: {body: `<DescribeDBClustersResponse/>`}})
	if found, there, err := client.Describe(t.Context(), "baori-acme-run"); there || err != nil || found.ID != "" {
		t.Fatalf("an empty answer gave %+v %v %v", found, there, err)
	}
}
