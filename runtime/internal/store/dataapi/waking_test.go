package dataapi

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"
)

func wakeOn(t *testing.T, api *fakeAPI) (*Connector, *fakeClock) {
	t.Helper()
	server := httptest.NewServer(api.handler())
	t.Cleanup(server.Close)
	clock := &fakeClock{now: time.Unix(1700000000, 0)}
	return NewConnector(Config{
		Endpoint: server.URL, Region: testRegion, ResourceARN: testCluster, SecretARN: testSecret, Database: testDB,
		Clock: clock,
		Env: func(key string) string {
			return map[string]string{keyAccess: fakeKeyID, keySecret: "shhh"}[key]
		},
	}), clock
}

// @obligation AC-141
// Covers AC-141
func TestAC141AWakingClusterIsLookedAtEachSecondAndTakenAsAwakeForFourMinutes(t *testing.T) {
	api := &fakeAPI{realLeft: 16, realType: realAWSResumingType}
	store, clock := wakeOn(t, api)
	if err := store.Awake(t.Context(), 24*time.Second); err != nil || len(clock.slept) != 16 {
		t.Fatalf("a cluster awake after 16 looks gave %v after %d pauses", err, len(clock.slept))
	}
	calls := len(api.paths)
	clock.now = clock.now.Add(quietFor - time.Second)
	if err := store.Awake(t.Context(), 24*time.Second); err != nil || len(api.paths) != calls {
		t.Fatalf("a cluster heard lately was asked again: %v", err)
	}
	clock.now = clock.now.Add(time.Second)
	if err := store.Awake(t.Context(), 24*time.Second); err != nil || len(api.paths) != calls+1 {
		t.Fatalf("a quiet cluster was not asked again: %v", err)
	}
}

// @obligation AC-141
// Covers AC-141
func TestAC141AClusterStillWakingGivesErrResumingInsideTheTimeAndAnyOtherFailureIsLeftToTheStatement(t *testing.T) {
	store, clock := wakeOn(t, &fakeAPI{realLeft: 1000, realType: realAWSResumingType})
	began := clock.now
	err := store.Awake(t.Context(), 24*time.Second)
	if !errors.Is(err, ErrResuming) || clock.now.Sub(began) > 24*time.Second {
		t.Fatalf("a cluster that stays asleep gave %v after %v", err, clock.now.Sub(began))
	}
	refusing, _ := wakeOn(t, &fakeAPI{refuseType: "BadRequestException"})
	if err := refusing.Awake(t.Context(), time.Second); err != nil {
		t.Fatalf("a refusal that is no resume gave %v", err)
	}
	ended, stop := context.WithCancel(t.Context())
	stop()
	if err := refusing.Awake(ended, time.Second); err != nil {
		t.Fatalf("a caller that went away gave %v", err)
	}
}
