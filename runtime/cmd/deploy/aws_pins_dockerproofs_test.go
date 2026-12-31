//go:build dockerproofs

package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/logs"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/eventbridge"
)

// coolingPlan is an agent whose run waits by itself for a minute and then ends, so no person has to answer it.
const coolingPlan = `{"plan":1,"agent":"nudged","version":"1.0.0","steps":[{"id":"coolOff","kind":"wait","for":"1m"}]}`

// cooling builds a release of the proof's agent image that holds the waiting plan and a label of its own, so two
// releases have two digests. It runs live, as a production release does: a guard on fakes passes over a wait, and seals
// run inputs under a key of its own copy that the next version cannot open.
func (p *wakeProof) cooling(t *testing.T, from, name string) string {
	t.Helper()
	dir := t.TempDir()
	for file, text := range map[string]string{
		"nudged.json": coolingPlan,
		"Dockerfile":  "FROM " + from + "\nCOPY nudged.json /var/task/plans/nudged.json\nENV BAORI_GUARD_MODE=live\nLABEL release=" + name + "\n",
	} {
		//nolint:gosec // the guard's own user reads it
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tag := "acme/agent-proof:" + p.suffix + "-" + name
	docker(t, "build", "-q", "-t", tag, dir)
	return tag
}

// liveDigest is the digest of the image the function runs.
func (p *wakeProof) liveDigest(t *testing.T, id string) string {
	t.Helper()
	function, found, err := lambda.Client{Call: p.client(lambda.Service)}.Get(t.Context(), id)
	_, digest, named := strings.Cut(function.ImageURI, "@")
	if err != nil || !found || !named {
		t.Fatalf("AC-95 the function reads %+v, %v, %v", function, found, err)
	}
	return digest
}

// pinnedOn asks the environment's own guard and wants its one waiting run on one release and none without a release.
func pinnedOn(t *testing.T, made *awsdriver.Driver, environment drivers.EnvironmentRef, digest string) {
	t.Helper()
	found, err := made.ReadPins(t.Context(), environment)
	if err != nil || found.Unrecorded != nil || len(found.Releases) != 1 || found.Releases[0].Runs != 1 ||
		string(found.Releases[0].ReleaseDigest) != digest {
		t.Fatalf("AC-100 the guard says %+v, %v, want one run on %s", found, err, digest)
	}
}

// handed says whether the function's log holds the line of a run handed to the version it started on.
func (p *wakeProof) handed(t *testing.T, id string) bool {
	t.Helper()
	var read struct {
		Events []struct {
			Message string `json:"message"`
		} `json:"events"`
	}
	in := map[string]any{"logGroupName": logs.FunctionGroup(id)}
	if err := p.client(logs.Service).JSON(t.Context(), "1.1", "Logs_20140328.FilterLogEvents", in, &read); err != nil {
		t.Fatalf("AC-105 reading the function's log: %v", err)
	}
	for _, event := range read.Events {
		if strings.Contains(event.Message, "a run was handed to the version it started on") {
			return true
		}
	}
	return false
}

// statusOf reads the first run, as the schedule may add one that is skipped while it waits.
func statusOf(t *testing.T, db *sql.DB) string {
	t.Helper()
	var status string
	if err := db.QueryRowContext(t.Context(), `SELECT status FROM runs ORDER BY ord LIMIT 1`).Scan(&status); err != nil {
		t.Fatalf("AC-105 reading the run: %v", err)
	}
	return status
}

// The real runtime image on floci: a run records the release it started on, a removal is refused while that run
// waits and takes nothing away, a second release leaves the run on the first, the second version hands it back to the
// first, which ends it, and only then does the removal go through.
//
// @obligation AC-95 AC-100 AC-105
//
//nolint:gocyclo,funlen // one scenario, read top to bottom
func TestAC95ARemovalWaitsForARunThatTheVersionItStartedOnEnds(t *testing.T) {
	p := needWakeProof(t)
	p.boundary(t)
	p.registryLogin(t)
	runtime, digest := p.pinRuntime(t)
	base := p.buildAgent(t, runtime+"@"+digest)
	environment := p.deploy(t, digest, p.cooling(t, base, "first"))
	first := p.liveDigest(t, environment.ID)
	p.invoke(t, environment.ID, json.RawMessage(lambdart.PingEvent))
	name := wakes.RouteName(entries.Route{Kind: entries.KindSchedule, Address: p.address(), Agent: "nudged"})
	p.invoke(t, environment.ID, eventOf(t, name, time.Now().UTC().Truncate(wakeCadence)))
	made, err := awsdriver.ForDeploy(func(key string) string { return p.b.env[key] }, p.b.trusted.Public(), wakeSource)
	if err != nil {
		t.Fatal(err)
	}
	db := p.db(t, p.database)
	pinnedOn(t, made, environment, first)
	waiting := new(*drivers.RunsWaitingError)
	if _, err := made.Remove(t.Context(), environment); !errors.As(err, waiting) || (*waiting).Runs != 1 {
		t.Fatalf("AC-95 a removal under a waiting run gave %v", err)
	}
	p.deploy(t, digest, p.cooling(t, base, "second"))
	p.remove(t, name)
	if second := p.liveDigest(t, environment.ID); second == first {
		t.Fatalf("AC-105 the second release is the first one, %s", first)
	}
	if !stepplan.Final(statusOf(t, db)) {
		pinnedOn(t, made, environment, first)
	}
	if !until(t, 4*time.Minute, func() bool {
		p.invoke(t, environment.ID, json.RawMessage(eventbridge.Input(wakes.Payload{
			Kind: wakes.KindSweep, Name: wakes.DailyName, At: time.Now().UTC().Format(time.RFC3339),
		})))
		return stepplan.Final(statusOf(t, db))
	}) {
		t.Fatalf("AC-105 the run never ended, it reads %s", statusOf(t, db))
	}
	if !until(t, 30*time.Second, func() bool { return p.handed(t, environment.ID) }) {
		t.Fatal("AC-105 the run ended with no hand-over in the function's log")
	}
	removed, err := made.Remove(t.Context(), environment)
	if err != nil || len(removed.KeptData) == 0 {
		t.Fatalf("AC-95 the removal with no run left gave %+v, %v", removed, err)
	}
	_, found, err := lambda.Client{Call: p.client(lambda.Service)}.Get(t.Context(), environment.ID)
	if err != nil || found {
		t.Fatalf("AC-95 after the removal the function is there: %v, %v", found, err)
	}
}
