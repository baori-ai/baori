package rds_test

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/rds"
	"github.com/baori-ai/baori/runtime/internal/store/dataapi"
)

const (
	region  = "eu-west-1"
	account = "123456789012"
	yes     = "true"
)

// fakeRDS answers the RDS Query API as RDS does: a cluster or writer made twice is refused with its fault, and
// DescribeDBClusters reads a cluster back or answers DBClusterNotFoundFault.
type fakeRDS struct {
	mu       sync.Mutex
	clusters map[string]url.Values
	status   map[string]string
	writers  map[string]url.Values
	calls    []string
	lostOnce string
	// secrets maps a cluster to the ARN of the secret RDS keeps its password in; a cluster not here has none yet.
	secrets map[string]string
}

func fault(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`<ErrorResponse><Error><Code>` + code + `</Code></Error></ErrorResponse>`))
}

func formOf(r *http.Request) url.Values {
	body, _ := io.ReadAll(r.Body)
	form, _ := url.ParseQuery(string(body))
	return form
}

func (f *fakeRDS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	form := formOf(r)
	f.mu.Lock()
	defer f.mu.Unlock()
	action, id, known := f.noted(w, form)
	if !known {
		return
	}
	switch action {
	case "CreateDBCluster":
		if _, there := f.clusters[id]; there {
			fault(w, http.StatusBadRequest, "DBClusterAlreadyExistsFault")
			return
		}
		f.clusters[id], f.status[id] = form, "creating"
		if f.lostOnce == action {
			f.lostOnce = ""
			fault(w, http.StatusInternalServerError, "InternalFailure")
			return
		}
	case "CreateDBInstance":
		if _, there := f.writers[form.Get("DBInstanceIdentifier")]; there {
			fault(w, http.StatusBadRequest, "DBInstanceAlreadyExists")
			return
		}
		f.writers[form.Get("DBInstanceIdentifier")] = form
	case "DescribeDBClusters":
		held, there := f.clusters[id]
		if !there {
			fault(w, http.StatusNotFound, "DBClusterNotFoundFault")
			return
		}
		_, _ = w.Write([]byte(`<DescribeDBClustersResponse xmlns="http://rds.amazonaws.com/doc/2014-10-31/">` +
			`<DescribeDBClustersResult><DBClusters><DBCluster><DBClusterIdentifier>` + id + `</DBClusterIdentifier>` +
			`<DBClusterArn>` + rds.ClusterARN(region, account, id) + `</DBClusterArn><Status>` + f.status[id] +
			`</Status><Engine>` + held.Get("Engine") + `</Engine><EngineVersion>` + held.Get("EngineVersion") +
			`</EngineVersion><HttpEndpointEnabled>true</HttpEndpointEnabled>` + f.secretOf(id) + `</DBCluster></DBClusters>` +
			`</DescribeDBClustersResult></DescribeDBClustersResponse>`))
		return
	}
	_, _ = w.Write([]byte(`<` + action + `Response/>`))
}

// secretOf is the MasterUserSecret element of a cluster, empty when RDS has not named one.
func (f *fakeRDS) secretOf(id string) string {
	if f.secrets[id] == "" {
		return ""
	}
	return `<MasterUserSecret><SecretArn>` + f.secrets[id] + `</SecretArn><SecretStatus>active</SecretStatus>` +
		`</MasterUserSecret>`
}

func newRDS(t *testing.T) (*fakeRDS, rds.Client) {
	t.Helper()
	fake := &fakeRDS{clusters: map[string]url.Values{}, status: map[string]string{}, writers: map[string]url.Values{}}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, rds.Client{Call: &call.Client{
		Settings: aws.Settings{Region: region, Endpoint: server.URL}, Host: rds.Service, Service: rds.Service,
		Credentials: func(string) string { return "x" }, Clock: noWait{},
		Retry: call.Retry{Jitter: func(time.Duration) time.Duration { return 0 }},
	}}
}

type noWait struct{}

func (noWait) Now() time.Time                             { return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC) }
func (noWait) Sleep(context.Context, time.Duration) error { return nil }

func cluster(production bool) rds.Cluster {
	return rds.Cluster{
		ID: "baori-acme-production-1-run", Writer: "baori-acme-production-1-run-writer", Production: production,
		Tags: map[string]string{"baori:environment": "baori-acme-production-1"},
	}
}

// @obligation AC-30
// TestAC30TheRunDatabaseIsAurora163ServerlessV2WithTheDataAPIAndAWriter proves the cluster is Aurora PostgreSQL 16.3,
// scales from 0 units, pauses after 300 s, has the Data API on and its master password kept by RDS, deletion
// protection only in production, and one db.serverless writer.
func TestAC30TheRunDatabaseIsAurora163ServerlessV2WithTheDataAPIAndAWriter(t *testing.T) {
	for _, production := range []bool{true, false} {
		fake, client := newRDS(t)
		made := cluster(production)
		if err := client.Ensure(t.Context(), made); err != nil {
			t.Fatalf("AC-30 making the run database: %v", err)
		}
		sent := fake.clusters[made.ID]
		for key, want := range map[string]string{
			"Engine": "aurora-postgresql", "EngineVersion": "16.3", "EnableHttpEndpoint": yes,
			"ManageMasterUserPassword": yes, "ServerlessV2ScalingConfiguration.MinCapacity": "0",
			"ServerlessV2ScalingConfiguration.SecondsUntilAutoPause": "300", "Version": "2014-10-31",
			"DeletionProtection": strconv.FormatBool(production),
			"Tags.Tag.1.Key":     "baori:environment",
		} {
			if sent.Get(key) != want {
				t.Fatalf("AC-30 %s is %q, want %q", key, sent.Get(key), want)
			}
		}
		if sent.Has("MasterUserPassword") || sent.Get("ServerlessV2ScalingConfiguration.MaxCapacity") == "" {
			t.Fatalf("AC-30 the cluster was sent %v", sent)
		}
		writer := fake.writers[made.Writer]
		if writer.Get("DBInstanceClass") != "db.serverless" || writer.Get("DBClusterIdentifier") != made.ID ||
			len(fake.writers) != 1 {
			t.Fatalf("AC-30 the writer is %v", writer)
		}
	}
}

// @obligation AC-34
// TestAC34AClusterWithTheFixedNameIsFoundAndTheMissingWriterFinished proves a re-run, and a create whose answer was
// lost, find the cluster through DescribeDBClusters on DBClusterAlreadyExistsFault, make no second cluster or writer,
// and finish a writer a failed attach left missing.
func TestAC34AClusterWithTheFixedNameIsFoundAndTheMissingWriterFinished(t *testing.T) {
	fake, client := newRDS(t)
	fake.lostOnce = "CreateDBCluster"
	made := cluster(false)
	if err := client.Ensure(t.Context(), made); err != nil {
		t.Fatalf("AC-34 a lost create was not found again: %v", err)
	}
	if err := client.Ensure(t.Context(), made); err != nil {
		t.Fatalf("AC-34 a re-run failed: %v", err)
	}
	want := "CreateDBCluster,CreateDBCluster,DescribeDBClusters,CreateDBInstance," +
		"CreateDBCluster,DescribeDBClusters,CreateDBInstance"
	if got := strings.Join(fake.calls, ","); got != want || len(fake.clusters) != 1 || len(fake.writers) != 1 {
		t.Fatalf("AC-34 the calls were %s with %d clusters and %d writers", got, len(fake.clusters), len(fake.writers))
	}
	found, there, err := client.Describe(t.Context(), made.ID)
	if err != nil || !there || !found.DataAPI || found.ARN != rds.ClusterARN(region, account, made.ID) {
		t.Fatalf("AC-34 the cluster read back as %+v %v %v", found, there, err)
	}
}

// @obligation AC-34
// TestAC34AClusterBeingDeletedIsRefusedNotReused proves an attach onto a cluster AWS is deleting is refused with a
// named error, and that a cluster in deleting state still exists.
func TestAC34AClusterBeingDeletedIsRefusedNotReused(t *testing.T) {
	fake, client := newRDS(t)
	made := cluster(true)
	fake.clusters[made.ID], fake.status[made.ID] = url.Values{}, rds.StatusDeleting
	if err := client.Ensure(t.Context(), made); !errors.Is(err, rds.ErrDeleting) {
		t.Fatalf("AC-34 a deleting cluster gave %v", err)
	}
	if there, err := client.Exists(t.Context(), made.ID); !there || err != nil {
		t.Fatalf("AC-34 a deleting cluster does not exist: %v %v", there, err)
	}
	if there, err := client.Exists(t.Context(), "baori-none-run"); there || err != nil {
		t.Fatalf("AC-34 an absent cluster exists: %v %v", there, err)
	}
}

// clock is a scheduler.Clock that moves only when the store sleeps.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }

func (c *clock) Sleep(_ context.Context, wait time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(wait)
	return nil
}

// pausedDataAPI answers DatabaseResumingException, as a paused cluster does, until resumeAfter has passed on the
// clock, then runs the statement.
func pausedDataAPI(t *testing.T, at *clock, resumeAfter time.Duration) string {
	t.Helper()
	start := at.Now()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if at.Now().Sub(start) < resumeAfter {
			w.Header().Set("X-Amzn-Errortype", "DatabaseResumingException:http://internal.amazon.com/coral/")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"message":"resuming"}`))
			return
		}
		_, _ = w.Write([]byte(`{"numberOfRecordsUpdated":1}`))
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func openPaused(t *testing.T, resumeAfter time.Duration) (*sql.DB, *clock) {
	t.Helper()
	at := &clock{now: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)}
	db := sql.OpenDB(dataapi.NewConnector(dataapi.Config{
		Endpoint: pausedDataAPI(t, at, resumeAfter), Region: region, Database: rds.Database, Clock: at,
		ResourceARN: rds.ClusterARN(region, account, "baori-acme-production-1-run"),
		SecretARN:   "arn:aws:secretsmanager:" + region + ":" + account + ":secret:rds!cluster-x",
		Env:         func(string) string { return "x" },
	}))
	t.Cleanup(func() { _ = db.Close() })
	return db, at
}

// @obligation AC-36
// TestAC36APausedRunDatabaseIsRetriedLongEnoughForAResumeAfterADay proves store/dataapi, the client of the run
// database, retries DatabaseResumingException with bounded backoff long enough for the 30 s and more a resume after a
// day paused takes, then succeeds; and past its bound fails with the named dataapi.ErrResuming.
func TestAC36APausedRunDatabaseIsRetriedLongEnoughForAResumeAfterADay(t *testing.T) {
	db, at := openPaused(t, 35*time.Second)
	start := at.Now()
	if _, err := db.ExecContext(t.Context(), `INSERT INTO runs (id) VALUES ($1)`, "r1"); err != nil {
		t.Fatalf("AC-36 a resume of 35 s was not waited for: %v", err)
	}
	if waited := at.Now().Sub(start); waited < 35*time.Second || waited > dataapi.DefaultResumeBudget {
		t.Fatalf("AC-36 the store waited %v", waited)
	}
	never, at := openPaused(t, 24*time.Hour)
	start = at.Now()
	_, err := never.ExecContext(t.Context(), `INSERT INTO runs (id) VALUES ($1)`, "r1")
	if !errors.Is(err, dataapi.ErrResuming) || strings.Contains(err.Error(), "secret") {
		t.Fatalf("AC-36 a cluster that never resumes gave %v", err)
	}
	if waited := at.Now().Sub(start); waited < dataapi.DefaultResumeBudget || waited > 2*dataapi.DefaultResumeBudget {
		t.Fatalf("AC-36 the store gave up after %v, not its bound", waited)
	}
}

// @obligation AC-30
// TestAC30ReachReadsTheClusterARNAndTheRDSSecretARNAndNoValue proves Reach gives the cluster's own ARN and the ARN of
// the secret RDS named for it, refuses a cluster with no such secret yet and one that is not there, and never asks
// Secrets Manager for the secret's value.
func TestAC30ReachReadsTheClusterARNAndTheRDSSecretARNAndNoValue(t *testing.T) {
	fake, client := newRDS(t)
	made := cluster(false)
	if err := client.Ensure(t.Context(), made); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Reach(t.Context(), made.ID); !errors.Is(err, rds.ErrNoSecret) {
		t.Fatalf("AC-30 a cluster with no RDS secret yet was reached: %v", err)
	}
	secret := "arn:aws:secretsmanager:" + region + ":" + account + ":secret:rds!cluster-0a1b-c2d3"
	fake.mu.Lock()
	fake.secrets = map[string]string{made.ID: secret}
	fake.mu.Unlock()
	found, err := client.Reach(t.Context(), made.ID)
	if err != nil || found.ARN != rds.ClusterARN(region, account, made.ID) || found.SecretARN != secret {
		t.Fatalf("AC-30 Reach gave %+v (%v)", found, err)
	}
	if _, err := client.Reach(t.Context(), "baori-other-run"); !errors.Is(err, rds.ErrMissing) {
		t.Fatalf("AC-30 a cluster not there was reached: %v", err)
	}
	for _, sent := range fake.calls {
		if strings.Contains(sent, "Secret") {
			t.Fatalf("AC-30 Reach asked for a secret: %v", fake.calls)
		}
	}
}
