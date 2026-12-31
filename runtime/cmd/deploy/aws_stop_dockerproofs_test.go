//go:build dockerproofs

package main

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/rds"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// stopLanes is the cap of the function before the stop, and consoleLanes what the console keeps of it.
const (
	stopLanes    = 40
	consoleLanes = 10
)

// controlled reads the control in force from the run database itself.
func controlled(t *testing.T, db *sql.DB) string {
	t.Helper()
	var action string
	if err := db.QueryRowContext(t.Context(), `SELECT action FROM control_state`).Scan(&action); err != nil {
		t.Fatalf("reading the control in force: %v", err)
	}
	return action
}

// resting reads the least capacity and the pause of the environment's cluster back from floci.
func (p *wakeProof) resting(t *testing.T, cluster string) string {
	t.Helper()
	var answer struct {
		Scaling struct {
			Least string `xml:"MinCapacity"`
			Idle  string `xml:"SecondsUntilAutoPause"`
		} `xml:"DescribeDBClustersResult>DBClusters>DBCluster>ServerlessV2ScalingConfiguration"`
	}
	err := p.client(rds.Service).Query(t.Context(), "2014-10-31", url.Values{
		"Action": {"DescribeDBClusters"}, "DBClusterIdentifier": {cluster},
	}, &answer)
	if err != nil {
		t.Fatalf("AC-93 reading the cluster back: %v", err)
	}
	return answer.Scaling.Least + " " + answer.Scaling.Idle
}

// rests sets each sleep mode and reads it back.
func (p *wakeProof) rests(t *testing.T, made *awsdriver.Driver, environment drivers.EnvironmentRef) {
	t.Helper()
	for _, rest := range []struct{ mode, reads string }{
		{drivers.SleepStayAwake, "0.5 "}, {drivers.SleepPause, "0.0 300"},
	} {
		if err := made.SetSleep(t.Context(), environment, rest.mode); err != nil {
			t.Fatalf("AC-93 %s: %v", rest.mode, err)
		}
		if got := p.resting(t, environment.ID+"-run"); got != rest.reads {
			t.Fatalf("AC-93 after %s the cluster reads %q, want %q", rest.mode, got, rest.reads)
		}
	}
}

// The gate's driver on the real runtime image: the image's own guard, a Lambda container on floci with the Data API
// store, wakes its database, raises an emergency stop twice, and releases it. The flag is read in Postgres and the
// cap on floci, so neither is the driver's word alone.
//
// @obligation AC-85 AC-86 AC-89 AC-93 AC-94
//
//nolint:gocognit,gocyclo,funlen // one scenario, read top to bottom
func TestAC86TheRuntimeImageRaisesAndReleasesAStopAndWakesItsDatabase(t *testing.T) {
	p := needWakeProof(t)
	p.boundary(t)
	p.registryLogin(t)
	runtime, digest := p.pinRuntime(t)
	environment := p.deploy(t, digest, p.buildAgent(t, runtime+"@"+digest))
	p.invoke(t, environment.ID, json.RawMessage(lambdart.PingEvent))
	made, err := awsdriver.ForDeploy(func(key string) string { return p.b.env[key] }, p.b.trusted.Public(), wakeSource)
	if err != nil {
		t.Fatal(err)
	}
	functions := lambda.Client{Call: p.client(lambda.Service)}
	lanes := func(want int) {
		t.Helper()
		if got, err := functions.LanesOf(t.Context(), environment.ID); err != nil || got != want {
			t.Fatalf("AC-86 the cap reads %d (%v), want %d", got, err, want)
		}
	}
	if err := functions.Lanes(t.Context(), environment.ID, stopLanes); err != nil {
		t.Fatal(err)
	}
	if !until(t, time.Minute, func() bool {
		state, err := made.WakeDatabase(t.Context(), environment)
		return err == nil && state == drivers.DatabaseAwake
	}) {
		t.Fatal("AC-94 the run database never answered awake")
	}
	p.rests(t, made, environment)
	db := p.db(t, p.database)
	asked := drivers.Asked{Kind: "person", Key: "K-1", Person: "sara", At: time.Now(), Issued: time.Now()}
	for _, again := range []bool{false, true} {
		halves, err := made.RaiseStop(t.Context(), environment, asked)
		if err != nil || !halves.Whole() || halves.Already != again {
			t.Fatalf("AC-86 raising the stop (again: %v) gave %+v, %v", again, halves, err)
		}
		lanes(consoleLanes)
		if held := controlled(t, db); held != store.ControlEmergencyStop {
			t.Fatalf("AC-86 the run database holds %q", held)
		}
	}
	asked.At, asked.Issued = time.Now(), time.Now()
	halves, err := made.ReleaseStop(t.Context(), environment, asked)
	if err != nil || halves.Flag != drivers.FlagCleared || halves.Capacity != drivers.CapacityRestored {
		t.Fatalf("AC-89 releasing the stop gave %+v, %v", halves, err)
	}
	lanes(stopLanes)
	if held := controlled(t, db); held == store.ControlEmergencyStop {
		t.Fatalf("AC-89 the run database still holds %q", held)
	}
}
