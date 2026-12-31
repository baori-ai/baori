//go:build awssandbox

package sandbox_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/logs"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/s3"
	probe "github.com/baori-ai/baori/runtime/internal/drivers/aws/sandbox"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/dataapi"
)

// The measures that take many samples or need days. With no sandbox account each says by its name that it is off and
// ends, as the other live checks do. Once an account is set every other setting is required, so a wrong setup fails.

// measuring is configured when a sandbox account is set, and otherwise says that this measure is off.
func measuring(t *testing.T, keys ...string) (s sandbox, on bool) {
	t.Helper()
	if os.Getenv(aws.SandboxKey) == "" {
		t.Logf("%s is off and measured nothing: set %s to a sandbox account", t.Name(), aws.SandboxKey)
		return sandbox{}, false
	}
	return configured(t, keys...), true
}

// The sizes of the Data API search: from one byte to past what AWS documents for a statement and an answer.
const (
	dataAPIHigh = 8 << 20
	dataAPIStep = 4 << 10
	meteredSize = 32 << 10
	runSteps    = 5
)

// tooLarge says whether the Data API refused a call for its size, so any other failure ends the search.
func tooLarge(err error) bool {
	said := strings.ToLower(err.Error())
	return call.IsStatus(err, http.StatusRequestEntityTooLarge) || strings.Contains(said, "size") ||
		strings.Contains(said, "exceed") || strings.Contains(said, "too large") || strings.Contains(said, "too long")
}

// The Data API limits: the largest statement parameter it takes and the largest answer it gives.
func TestSandboxDataAPILimits(t *testing.T) {
	s, on := measuring(t, keyCluster, keySecret)
	if !on {
		return
	}
	client := s.client(dataapi.Service)
	ask := func(sql, text string) (bool, error) {
		in := map[string]any{
			"resourceArn": os.Getenv(keyCluster), "secretArn": os.Getenv(keySecret), "database": "postgres", "sql": sql,
			"parameters": []map[string]any{{"name": "given", "value": map[string]string{"stringValue": text}}},
		}
		err := client.REST(t.Context(), http.MethodPost, "/Execute", nil, in, nil)
		if err != nil && tooLarge(err) {
			return false, nil
		}
		return err == nil, err
	}
	taken, refused, err := probe.Largest(1, dataAPIHigh, dataAPIStep, func(size int) (bool, error) {
		return ask("SELECT length(:given)", strings.Repeat("x", size))
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("A9 real-AWS Data API: a parameter of %d bytes was taken, %d refused", taken, refused)
	taken, refused, err = probe.Largest(1, dataAPIHigh, dataAPIStep, func(size int) (bool, error) {
		return ask(fmt.Sprintf("SELECT repeat(:given, %d)", size), "x")
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("A9 real-AWS Data API: an answer of %d bytes was given, %d refused", taken, refused)
}

// counted counts the Data API calls of a store and the 32 KB parts they are billed by.
type counted struct{ calls, parts atomic.Int64 }

func (c *counted) RoundTrip(r *http.Request) (*http.Response, error) {
	answer, err := http.DefaultTransport.RoundTrip(r)
	c.calls.Add(1)
	size := max(r.ContentLength, 0)
	if err == nil {
		size += max(answer.ContentLength, 0)
	}
	c.parts.Add(size/meteredSize + 1)
	return answer, err
}

// The cost of a run on the Data API: how many calls the store makes for one run of runSteps steps, to be priced with
// the account's own bill. The model, the function and the cluster's capacity are not in it.
func TestSandboxDataAPICallsPerRun(t *testing.T) {
	s, on := measuring(t, keyCluster, keySecret)
	if !on {
		return
	}
	count := &counted{}
	admin := sql.OpenDB(dataapi.NewConnector(s.dataAPI("postgres")))
	t.Cleanup(func() { _ = admin.Close() })
	cfg := s.dataAPI(s.sandboxDatabase(t, admin))
	cfg.Client = &http.Client{Transport: count, Timeout: time.Minute}
	opened, err := dataapi.Open(t.Context(), sandboxName, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	count.calls.Store(0)
	count.parts.Store(0)
	run := store.Run{ID: "run_" + randomSuffix(t), Agent: sandboxName, Status: store.RunRunning, Created: time.Now().UTC()}
	if err := opened.CreateRun(run); err != nil {
		t.Fatal(err)
	}
	for at := range runSteps {
		path := fmt.Sprintf("step-%d", at)
		step := store.StepResult{Path: path, Status: events.StatusDone, Attempt: 1, Started: run.Created}
		if err := opened.SaveStep(run.ID, step.Path, step); err != nil {
			t.Fatal(err)
		}
	}
	run.Status = store.RunCompleted
	if err := opened.UpdateRun(run); err != nil {
		t.Fatal(err)
	}
	t.Logf("A9 real-AWS Data API: %d calls and %d billed parts for the store of one run of %d steps",
		count.calls.Load(), count.parts.Load(), runSteps)
}

// pause waits, and ends the test when its context does.
func pause(t *testing.T, how time.Duration) {
	t.Helper()
	select {
	case <-t.Context().Done():
		t.Fatal("the test ended while it waited")
	case <-time.After(how):
	}
}

// wave sends copies calls at once, so each needs a copy of its own, and gives how long each took.
func wave(t *testing.T, made *driver.Driver, environment drivers.EnvironmentRef, copies int) []time.Duration {
	t.Helper()
	took, failed := make([]time.Duration, copies), make([]error, copies)
	var all sync.WaitGroup
	for at := range copies {
		all.Go(func() {
			started := time.Now()
			failed[at] = made.Wake(t.Context(), environment)
			took[at] = time.Since(started)
		})
	}
	all.Wait()
	for _, err := range failed {
		if err != nil {
			t.Fatal(err)
		}
	}
	return took
}

// The size of a wave, and the waves of warm calls: 30 cold and 150 warm samples.
const (
	waveCopies = 30
	warmWaves  = 5
)

// A1 over many samples: after one call that prepares the new version, a wave of calls at once meets no free copy, so
// each starts one, and the waves after it find those copies warm.
func TestSandboxColdAndWarmPercentiles(t *testing.T) {
	s, on := measuring(t, deploying()...)
	if !on {
		return
	}
	made, environment := s.deployed(t)
	first := wave(t, made, environment, 1)
	cold := wave(t, made, environment, waveCopies)
	warm := []time.Duration{}
	for range warmWaves {
		warm = append(warm, wave(t, made, environment, waveCopies)...)
	}
	t.Logf("A1 real-AWS first call of a new version %v; cold %s (one of them met the first call's copy); warm %s",
		first[0], probe.Spread(cold), probe.Spread(warm))
}

// A3 under load: provisioned copies are kept ready, then as many calls as copies and three times as many come at once.
func TestSandboxWarmCopiesUnderLoad(t *testing.T) {
	const ready = 5
	s, on := measuring(t, deploying()...)
	if !on {
		return
	}
	made, environment := s.deployed(t)
	started := time.Now()
	if err := made.ApplyScaling(t.Context(), environment, drivers.Scaling{Lanes: 4 * ready, Reserved: ready}); err != nil {
		t.Fatal(err)
	}
	path := "/2019-09-30/functions/" + environment.ID + "/provisioned-concurrency"
	for status := ""; status != "READY"; {
		if time.Since(started) > 10*time.Minute {
			t.Fatalf("the provisioned copies are %q after ten minutes", status)
		}
		pause(t, 5*time.Second)
		var got struct{ Status string }
		if err := s.client("lambda").REST(t.Context(), http.MethodGet, path, url.Values{"Qualifier": {"live"}}, nil,
			&got); err != nil {
			t.Fatal(err)
		}
		status = got.Status
	}
	t.Logf("A3 real-AWS %d provisioned copies ready after %v", ready, time.Since(started))
	t.Logf("A3 real-AWS as many calls as copies: %s", probe.Spread(wave(t, made, environment, ready)))
	t.Logf("A3 real-AWS three times as many: %s", probe.Spread(wave(t, made, environment, 3*ready)))
}

// kept is the note of one object the expiry test wrote: when, and when S3 said it may go.
type kept struct {
	Written string `json:"written"`
	Due     string `json:"due"`
}

// A5: how long after its due time an object goes. Each run writes one object that lives a day and a note that stays,
// then looks at the objects of the last ten days, so the number needs a run on each of several days.
func TestSandboxObjectExpiry(t *testing.T) {
	s, on := measuring(t)
	if !on {
		return
	}
	client := s.client(s3.Service)
	name := "baori-sandbox-lifecycle-" + s.account
	rule := []s3.Rule{{ID: "sandbox-timing", Prefix: "timing/", ExpireDays: 1}}
	if err := (s3.Client{Call: client}).CreateBucket(t.Context(), name, map[string]string{sandboxTag: nightly},
		rule); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	object := func(ctx context.Context, method, folder string, day time.Time, body []byte) (call.Answer, error) {
		path := "/" + name + "/" + folder + "/" + day.Format(time.DateOnly)
		return client.Do(ctx, call.Request{Method: method, Path: path, Body: body})
	}
	written, err := object(t.Context(), http.MethodPut, "timing", now, []byte("probe"))
	if err != nil {
		t.Fatal(err)
	}
	note, _ := json.Marshal(kept{Written: now.Format(time.RFC3339), Due: written.Header.Get("X-Amz-Expiration")})
	if _, err := object(t.Context(), http.MethodPut, "notes", now, note); err != nil {
		t.Fatal(err)
	}
	for ago := 1; ago <= 10; ago++ {
		day := now.AddDate(0, 0, -ago)
		held, err := object(t.Context(), http.MethodGet, "notes", day, nil)
		if err != nil {
			continue
		}
		_, err = object(t.Context(), http.MethodGet, "timing", day, nil)
		t.Logf("A5 real-AWS object %s: there %t at %s, note %s", day.Format(time.DateOnly), err == nil,
			now.Format(time.RFC3339), held.Body)
	}
}

// The repeating schedule of A7: ten due times, each far enough apart that the scheduler's own retries, about 60 and
// 110 seconds after a failed delivery, come before the next.
const (
	cronEvery = 2 * time.Minute
	cronTimes = 10
)

// A7 for a repeating schedule, due at each even minute: how late each start of the function is after its due time, read
// from the START lines of its log group, as nothing else calls it.
func TestSandboxCronLateness(t *testing.T) {
	s, on := measuring(t, deploying()...)
	if !on {
		return
	}
	made, environment := s.deployed(t)
	first := time.Now().Add(cronEvery).UTC().Truncate(cronEvery)
	if err := made.Schedule(t.Context(), environment, drivers.Wake{
		ID: "sandbox-cron", Kind: drivers.WakeEvery, At: first, Every: cronEvery,
	}); err != nil {
		t.Fatal(err)
	}
	pause(t, time.Until(first.Add(cronTimes*cronEvery)))
	var read struct {
		Events []struct {
			Timestamp int64 `json:"timestamp"`
		} `json:"events"`
	}
	in := map[string]any{
		"logGroupName": logs.FunctionGroup(environment.ID), "filterPattern": `"START RequestId"`,
		"startTime": first.UnixMilli(), "endTime": time.Now().UnixMilli(),
	}
	if err := s.client(logs.Service).JSON(t.Context(), "1.1", "Logs_20140328.FilterLogEvents", in, &read); err != nil {
		t.Fatalf("reading the starts of the function: %v", err)
	}
	starts := make([]time.Time, 0, len(read.Events))
	for _, event := range read.Events {
		starts = append(starts, time.UnixMilli(event.Timestamp))
	}
	late := probe.Lateness(first, cronEvery, starts)
	if len(late) == 0 {
		t.Fatalf("no start in %s after %s", logs.FunctionGroup(environment.ID), first)
	}
	t.Logf("A7 real-AWS repeating schedule: %d of %d due times started, late by %s", len(late), cronTimes,
		probe.Spread(late))
}
