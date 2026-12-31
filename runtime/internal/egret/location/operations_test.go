package location

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/assume"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

const (
	callWake  = "wake baori-env-staging"
	callRaise = "raise baori-env-staging"
	callPause = "pause baori-env-staging"
)

// Two locations hold one environment: what would change it for both is refused naming both, and a deploy too, while an
// emergency stop, a sleep and a wake run and the stop names both.
//
// @obligation AC-74
func TestAC74ASharedEnvironmentTakesAStopAndNoRemovalRetentionOrDeploy(t *testing.T) {
	r := newOpsRig(t)
	r.attach(t, berlin, staging, "baori-env-staging")
	for _, operation := range []string{OpRunningRemove, OpLifecycleSet} {
		got := r.send(t, egretKey, r.ask(operation))
		got.is(t, http.StatusConflict, chain.CodeLocationShared)
		if !strings.Contains(string(got.raw), place) || !strings.Contains(string(got.raw), berlin) {
			t.Fatalf("AC-74 the refusal %s does not name both locations", got.raw)
		}
	}
	deploys := newDeployRig(t, nil)
	if err := deploys.attached.Mark(berlin, staging, Attachment{
		LocationID: "123456789012:eu-central-1", EnvironmentID: stagingRef,
	}); err != nil {
		t.Fatal(err)
	}
	deploys.send(t, stagingPath, deploys.upload(t, 1, 1)).is(t, http.StatusConflict, chain.CodeLocationShared)
	r.called(t)
	r.send(t, egretKey, r.ask(OpSleepSet)).good(t)
	r.send(t, egretKey, r.ask(OpConsoleWake)).good(t)
	answer := r.send(t, egretKey, r.ask(OpStopRaise)).good(t)
	want := []contract.GateUploadLocation{berlin, place}
	if !slices.Equal(answer.Result.SharedLocations, want) {
		t.Fatalf("AC-74 the stop named %v, want %v", answer.Result.SharedLocations, want)
	}
	r.called(t, callPause, callWake, callRaise)
}

// refusal is one request the gate refuses, with its code and how many audit lines it leaves.
type refusal struct {
	name   string
	send   func(t *testing.T, r *opsRig) sent
	status int
	code   string
	lines  int
}

func signedBy(key, operation string, change ...func(map[string]any)) func(*testing.T, *opsRig) sent {
	return func(t *testing.T, r *opsRig) sent {
		t.Helper()
		return r.send(t, key, r.ask(operation, change...))
	}
}

func unproved() []refusal {
	return []refusal{
		{"wrong media type", func(t *testing.T, r *opsRig) sent {
			t.Helper()
			return r.post(t, operationsPath, "application/json", r.w.gateBundle(t, egretKey, r.ask(OpDatabaseWake)))
		}, http.StatusBadRequest, chain.CodeWrongMediaType, 0},
		{"oversize body", func(t *testing.T, r *opsRig) sent {
			t.Helper()
			return r.post(t, operationsPath, dsse.BundleMediaType, make([]byte, chain.LocationMaxBody+1))
		}, http.StatusRequestEntityTooLarge, chain.CodeBodyTooLarge, 0},
		{"no bundle", func(t *testing.T, r *opsRig) sent {
			t.Helper()
			return r.post(t, operationsPath, dsse.BundleMediaType, []byte("{}"))
		}, http.StatusBadRequest, chain.CodeBadBundle, 0},
		{"another payload type", func(t *testing.T, r *opsRig) sent {
			t.Helper()
			return r.post(t, operationsPath, dsse.BundleMediaType, r.w.bundle(t, person, r.ask(OpDatabaseWake)))
		}, http.StatusBadRequest, chain.CodeBadBundle, 0},
		{"bad signature", signedBy(stranger, OpDatabaseWake), http.StatusForbidden, chain.CodeSignerNotTrusted, 0},
	}
}

// proved are the refusals of a request somebody trusted signed.
func proved() []refusal {
	return []refusal{
		{
			"operation not offered, before its shape", signedBy(egretKey, "scaling.set", with("lanes", 900)),
			http.StatusForbidden, chain.CodeGateOperationNotOffered, 1,
		},
		{
			"wrong shape", signedBy(egretKey, OpDatabaseWake, with("account", "123456789012")),
			http.StatusBadRequest, chain.CodeBadBundle, 1,
		},
		{
			"other server", signedBy(egretKey, OpDatabaseWake, with("server", strings.Repeat("cd", 32))),
			http.StatusConflict, chain.CodeGateOtherServer, 1,
		},
		{
			"other location", signedBy(egretKey, OpDatabaseWake, with("location", berlin)),
			http.StatusConflict, chain.CodeLocationOtherLocation, 1,
		},
		{
			"not attached", signedBy(egretKey, OpDatabaseWake, with("environment", qa)),
			http.StatusConflict, chain.CodeLocationNotAttached, 1,
		},
		{
			"caller not allowed", signedBy(egretKey, OpStopRelease),
			http.StatusForbidden, chain.CodeGateCallerNotAllowed, 1,
		},
		{
			"production with no present person", signedBy(strictBot, OpSleepSet, with("environment", Production)),
			http.StatusForbidden, chain.CodeLocationNeedsPerson, 1,
		},
		{
			"Egret removing production", signedBy(egretKey, OpRunningRemove, with("environment", Production)),
			http.StatusForbidden, chain.CodeLocationNeedsPerson, 1,
		},
	}
}

// Each refusal has its own code, reaches no driver and spends no nonce, and is one audit line once the signature is
// proved.
//
// @obligation AC-78
func TestAC78EachRefusalHasItsOwnCodeAndReachesNoDriver(t *testing.T) {
	for _, c := range append(unproved(), proved()...) {
		t.Run(c.name, func(t *testing.T) {
			r := newOpsRig(t)
			c.send(t, r).is(t, c.status, c.code)
			lines := r.lines(t)
			if len(lines) != c.lines || (c.lines == 1 && (lines[0].Code != c.code || lines[0].Outcome != auditRefused)) {
				t.Fatalf("AC-78 the audit holds %+v, want %d line of %s", lines, c.lines, c.code)
			}
			if _, err := os.Stat(filepath.Join(r.dir, nonceFolder)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("AC-78 a refused request spent a nonce (%v)", err)
			}
			r.called(t)
		})
	}
}

// @obligation AC-78
func TestAC78AUsedNonceAndAMissingRoleAreRefusedAfterTheCallerIsProved(t *testing.T) {
	r := newOpsRig(t)
	body := r.w.gateBundle(t, egretKey, r.ask(OpDatabaseWake))
	r.post(t, operationsPath, dsse.BundleMediaType, body).good(t)
	r.post(t, operationsPath, dsse.BundleMediaType, body).is(t, http.StatusConflict, chain.CodeGateRequestReplayed)
	r.called(t, callWake)
	for err, code := range map[error]string{
		assume.ErrMissing: chain.CodeLocationRoleMissing, assume.ErrRefused: chain.CodeLocationRoleRefused,
	} {
		r = newOpsRig(t)
		r.options.DriverFor = func(context.Context, Place) (drivers.Driver, error) { return nil, err }
		r.start()
		r.send(t, egretKey, r.ask(OpDatabaseWake)).is(t, http.StatusForbidden, code)
		if lines := r.lines(t); len(lines) != 1 || lines[0].Code != code {
			t.Fatalf("AC-78 the audit holds %+v, want one line of %s", lines, code)
		}
	}
}

// @obligation AC-79
func TestAC79ARequestLivesThreeHundredSecondsAndIsNeverFromTheFuture(t *testing.T) {
	for _, c := range []struct {
		name   string
		age    time.Duration
		status int
		code   string
	}{
		{"300 seconds old", 300 * time.Second, http.StatusOK, ""},
		{"301 seconds old", 301 * time.Second, http.StatusConflict, chain.CodeGateRequestExpired},
		{"issued in the future", -time.Second, http.StatusConflict, chain.CodeGateRequestExpired},
	} {
		r := newOpsRig(t)
		doc := r.ask(OpDatabaseWake)
		r.now = r.now.Add(c.age)
		if got := r.send(t, egretKey, doc); got.status != c.status || got.code != c.code {
			t.Errorf("AC-79 %s: got %d %s, want %d %s", c.name, got.status, got.raw, c.status, c.code)
		}
	}
	r := newOpsRig(t)
	long := r.ask(OpDatabaseWake, with("expires_at", r.now.Add(301*time.Second).Format(time.RFC3339)))
	r.send(t, egretKey, long).is(t, http.StatusConflict, chain.CodeGateRequestExpired)
}

// The kept outcome answers a retry with the same key and a new nonce, also after a restart, for 24 hours, and the
// driver is called once. The same key for another wish is refused.
//
// @obligation AC-80
func TestAC80ARetryWithTheSameKeyGetsTheKeptOutcomeAndCallsTheDriverOnce(t *testing.T) {
	r := newOpsRig(t)
	same := with("idempotency_key", "wish-of-the-evening")
	first := r.send(t, egretKey, r.ask(OpSleepSet, same)).good(t)
	again := r.send(t, egretKey, r.ask(OpSleepSet, same)).good(t)
	r.start()
	r.now = r.now.Add(23 * time.Hour)
	later := r.send(t, egretKey, r.ask(OpSleepSet, same)).good(t)
	if again.Outcome != first.Outcome || later.Outcome != first.Outcome || again.RequestDigest == first.RequestDigest {
		t.Fatalf("AC-80 the retries answered %+v and %+v, want the outcome of %+v", again, later, first)
	}
	r.send(t, egretKey, r.ask(OpSleepSet, same, mode(drivers.SleepStayAwake))).is(t, http.StatusConflict,
		chain.CodeGateIdempotencyMismatch)
	r.send(t, egretKey, r.ask(OpDatabaseWake, same)).is(t, http.StatusConflict, chain.CodeGateIdempotencyMismatch)
	r.send(t, person, r.ask(OpSleepSet, same, with("environment", Production))).good(t)
	r.called(t, callPause, "pause baori-env-production")
	r.now = r.now.Add(time.Hour)
	r.send(t, egretKey, r.ask(OpSleepSet, same)).good(t)
	r.called(t, callPause, "pause baori-env-production", callPause)
}

// @obligation AC-81
func TestAC81AFailedOperationIsFinishedByAFreshRequestAndNeverByTheSameBytes(t *testing.T) {
	r := newOpsRig(t)
	r.cloud.fail = true
	same := with("idempotency_key", "wish-of-the-evening")
	body := r.w.gateBundle(t, egretKey, r.ask(OpDatabaseWake, same))
	failed := r.post(t, operationsPath, dsse.BundleMediaType, body)
	failed.is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
	r.post(t, operationsPath, dsse.BundleMediaType, body).is(t, http.StatusConflict, chain.CodeGateRequestReplayed)
	r.send(t, egretKey, r.ask(OpDatabaseWake, same)).good(t)
	r.called(t, callWake, callWake)
	if strings.Contains(string(failed.raw), "arn:") || strings.Contains(string(failed.raw), plantedSecret) {
		t.Fatalf("AC-81 the answer %s carries the driver's error", failed.raw)
	}
}

// A sleep signed before a stay awake and delivered after it changes nothing, an old raise still raises, and a release
// signed before the last raise releases nothing.
//
// @obligation AC-82
func TestAC82ASettingSignedBeforeTheLastOneIsOldAndARaiseNeverIs(t *testing.T) {
	r := newOpsRig(t)
	sleep, raise, release := r.ask(OpSleepSet), r.ask(OpStopRaise), r.ask(OpStopRelease)
	r.now = r.now.Add(10 * time.Second)
	r.send(t, egretKey, r.ask(OpSleepSet, mode(drivers.SleepStayAwake))).good(t)
	r.send(t, egretKey, sleep).is(t, http.StatusConflict, chain.CodeGateRequestOld)
	r.now = r.now.Add(10 * time.Second)
	r.send(t, egretKey, r.ask(OpStopRaise)).good(t)
	r.send(t, egretKey, raise).good(t)
	r.send(t, person, release).is(t, http.StatusConflict, chain.CodeGateRequestOld)
	r.now = r.now.Add(time.Second)
	r.send(t, person, r.ask(OpStopRelease)).good(t)
	r.called(t, "stay_awake baori-env-staging", callRaise, callRaise, "release baori-env-staging")
}

// The guard knows of a stop the gate never saw, such as one raised at the console: it is told when the release was
// signed, and a release it calls older than the stop is answered as out of date.
//
// @obligation AC-82
func TestAC82AReleaseTheGuardCallsOlderThanItsStopIsOutOfDate(t *testing.T) {
	r := newOpsRig(t)
	r.cloud.old = true
	release, signed := r.ask(OpStopRelease), r.now
	r.now = r.now.Add(10 * time.Second)
	r.send(t, person, release).is(t, http.StatusConflict, chain.CodeGateRequestOld)
	if !r.cloud.issued.Equal(signed.Truncate(time.Second)) {
		t.Fatalf("AC-82 the driver was told the release was signed at %s, want %s", r.cloud.issued, signed)
	}
}

// brokenAudit is an audit file that cannot be written.
type brokenAudit struct{}

func (brokenAudit) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

// @obligation AC-83
func TestAC83WithNoAuditAWakeIsRefusedAndAStopRunsAndNamesTheGap(t *testing.T) {
	r := newOpsRig(t)
	r.options.Audit = &AuditLog{W: brokenAudit{}}
	r.start()
	r.send(t, egretKey, r.ask(OpDatabaseWake)).is(t, http.StatusInternalServerError, chain.CodeStateNotWritable)
	r.called(t)
	answer := r.send(t, egretKey, r.ask(OpStopRaise)).good(t)
	if answer.Result.AuditGap == nil || answer.Result.EmergencyStop.Flag != drivers.FlagRaised {
		t.Fatalf("AC-83 the stop answered %+v, want it raised with its audit gap named", answer.Result)
	}
	r.called(t, callRaise)
}

// @obligation AC-83
func TestAC83TheAuditSaysWhoAskedWhatAndNeverADriverSecret(t *testing.T) {
	r := newOpsRig(t)
	r.cloud.fail = true
	r.send(t, egretKey, r.ask(OpDatabaseWake)).is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
	r.send(t, person, r.ask(OpDatabaseWake)).good(t)
	if raw := r.audit.Bytes(); bytes.Contains(raw, []byte(plantedSecret)) || bytes.Contains(raw, []byte("arn:")) {
		t.Fatalf("AC-83 the audit holds the driver's text: %s", raw)
	}
	lines := r.lines(t)
	var ends []string
	for _, line := range lines {
		ends = append(ends, string(line.Signer)+" "+line.Outcome)
	}
	want := []string{"egret asked", "egret failed", "person asked", "person done"}
	if !slices.Equal(ends, want) {
		t.Fatalf("AC-83 the audit holds %v, want %v", ends, want)
	}
	last := lines[len(lines)-1]
	if last.KeyID == "" || last.Person == "" || !strings.HasPrefix(last.Digest, "sha256:") {
		t.Fatalf("AC-83 the last line %+v does not say who asked for what", last)
	}
	last.KeyID, last.Person, last.Digest = "", "", ""
	if whole := (OperationRecord{
		At: r.now.UTC(), Event: eventGateOperation, Operation: OpDatabaseWake, Server: server, Location: place,
		Environment: staging, Signer: SignerPerson, Outcome: outcomeDone,
	}); last != whole {
		t.Fatalf("AC-83 the last line is %+v, want %+v", last, whole)
	}
}

// A driver that hangs is given up on after its 60 seconds, and the next request for the environment gets its turn.
//
// @obligation AC-84
func TestAC84ADriverThatHangsIsGivenUpOnAndTheLockIsFree(t *testing.T) {
	r := newOpsRig(t)
	timer := make(chan time.Time, 1)
	r.options.After = func(limit time.Duration) <-chan time.Time {
		if limit != 60*time.Second {
			t.Errorf("AC-84 the limit is %s, want 60 seconds", limit)
		}
		return timer
	}
	r.start()
	r.cloud.hang = make(chan struct{})
	hung := r.cloud.hang
	defer close(hung)
	timer <- r.now.Add(60 * time.Second)
	r.send(t, egretKey, r.ask(OpDatabaseWake)).is(t, http.StatusBadGateway, chain.CodeLocationDriverFailed)
	r.cloud.mu.Lock()
	r.cloud.hang, r.cloud.fail = nil, false
	r.cloud.mu.Unlock()
	r.send(t, egretKey, r.ask(OpDatabaseWake)).good(t)
}

// A cloud that never answers keeps one operation in hand and more in the queue behind it. A stop is done right after
// the one in hand, so it waits for one limit at most, and the others go on after it in the order they came.
//
// @obligation AC-82
func TestAC82AStopGoesBeforeEveryOperationThatOnlyWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newOpsRig(t)
		r.cloud.hang = make(chan struct{})
		var asked sync.WaitGroup
		for range 3 {
			doc := r.ask(OpDatabaseWake)
			asked.Go(func() { r.send(t, person, doc) })
			synctest.Wait()
		}
		stop := r.ask(OpStopRaise)
		asked.Go(func() { r.send(t, person, stop) })
		synctest.Wait()
		close(r.cloud.hang)
		asked.Wait()
		r.called(t, callWake, callRaise, callWake, callWake)
	})
}
