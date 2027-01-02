package setup

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// @obligation AC-17
// TestAC17AHeldKeyIsReusedOnRestart proves a key held before a restart is used again with no form and the page shows
// the held state, enrolling or enrol-code-expired with its fix, and a restart before any paste serves the form again;
// a held file that is not this digest's key stops the start.
//
//nolint:gocyclo,funlen // one scenario, read top to bottom
func TestAC17AHeldKeyIsReusedOnRestart(t *testing.T) {
	first := newRig(t)
	if got := first.post("192.0.2.1:1", theKey); codeOf(got.body) != CodeAccepted {
		t.Fatalf("the key was not held: %s", codeOf(got.body))
	}
	again, err := open(t, baseEnv(), first.dir, first.store)
	if err != nil {
		t.Fatalf("restarting with a held key: %v", err)
	}
	key, err := again.page.ProofKey()(t.Context())
	if err != nil || string(key) != theKey || again.log.String() != "" {
		t.Fatalf("the held key was not used again at once: %q %v %q", key, err, again.log.String())
	}
	expectCopy(t, again.get().body, CodeEnrolling, [2]string{roleStatus, EnrollingSentence})
	if strings.Contains(again.get().body, "<form") {
		t.Fatalf("a restart with a held key served the form")
	}
	ctx, cancel := context.WithCancel(t.Context())
	expired := again.page.Enrol(func(context.Context, *http.Client, egret.EnrolRequest) error {
		return egret.ErrCodeExpired
	})
	done := make(chan error, 1)
	go func() { done <- expired(ctx, nil, egret.EnrolRequest{}) }()
	for codeOf(again.get().body) != egret.ErrCodeExpired.Code {
		select {
		case err := <-done:
			t.Fatalf("an expired enrol code stopped at once: %v", err)
		default:
		}
	}
	expectCopy(t, again.get().body, egret.ErrCodeExpired.Code, [2]string{roleAlert, "Get a new enrol code from " +
		"Egret, put it in this server's enrol code setting and restart the server. Your key is kept."})
	cancel()
	if err := <-done; !errors.Is(err, egret.ErrCodeExpired) {
		t.Fatalf("a stopped connector did not end with the expired code: %v", err)
	}
	fresh, _ := open(t, baseEnv(), t.TempDir(), nil)
	if !strings.Contains(fresh.get().body, `<form class="setup"`) {
		t.Fatalf("a restart before any paste did not serve the form")
	}
	if err := os.WriteFile(fresh.heldPath(), []byte(otherKey), 0o600); err != nil {
		t.Fatalf("writing the file: %v", err)
	}
	if _, err := open(t, baseEnv(), fresh.dir, nil); err == nil || leaks(err.Error(), otherKey) {
		t.Fatalf("a held key of another digest was used: %v", err)
	}
}

// @obligation AC-18
// TestAC18TheHeldKeyIsDeletedOnlyOnceEnrolmentIsSaved proves an enrolment that fails keeps the held key file for the
// next start, an enrolment Egret accepts keeps it too until the enrolled state is saved, so a failed save keeps it,
// and only Enrolled, run after the save, deletes it and closes the page.
//
//nolint:gocyclo,funlen // one scenario, read top to bottom
func TestAC18TheHeldKeyIsDeletedOnlyOnceEnrolmentIsSaved(t *testing.T) {
	r := newRig(t)
	if got := r.post("192.0.2.1:1", theKey); codeOf(got.body) != CodeAccepted {
		t.Fatalf("the key was not held: %s", codeOf(got.body))
	}
	used := r.page.Enrol(func(context.Context, *http.Client, egret.EnrolRequest) error { return egret.ErrCodeUsed })
	if err := used(t.Context(), nil, egret.EnrolRequest{}); !errors.Is(err, egret.ErrCodeUsed) {
		t.Fatalf("a refused enrolment gave %v", err)
	}
	if _, err := os.Stat(r.heldPath()); err != nil {
		t.Fatalf("a failed enrolment removed the held key: %v", err)
	}
	enrolled := r.page.Enrol(func(context.Context, *http.Client, egret.EnrolRequest) error { return nil })
	if err := enrolled(t.Context(), nil, egret.EnrolRequest{}); err != nil {
		t.Fatalf("enrolling: %v", err)
	}
	if _, err := os.Stat(r.heldPath()); err != nil {
		t.Fatalf("an accepted enrolment removed the held key before its state was saved: %v", err)
	}
	saved := r.page.Enrolled()
	if saved == nil {
		t.Fatalf("an open page gave no enrolled hook")
	}
	saved()
	if _, err := os.Stat(r.heldPath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a saved enrolment kept the held key: %v", err)
	}
	if got := r.get(); codeOf(got.body) != CodeClosed || r.page.Enrolled() != nil {
		t.Fatalf("the page did not close after enrolment: %s", codeOf(got.body))
	}
	stuck := newRig(t)
	stuck.post("192.0.2.1:1", theKey)
	if err := os.Remove(stuck.heldPath()); err != nil || os.Mkdir(stuck.heldPath(), 0o700) != nil {
		t.Fatalf("putting a folder in the key's place: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stuck.heldPath(), "x"), nil, 0o600); err != nil {
		t.Fatalf("filling the folder: %v", err)
	}
	stuck.page.Enrolled()()
	if !strings.Contains(stuck.log.String(), "could not be removed") {
		t.Fatalf("a key file that could not be removed was not logged: %s", stuck.log.String())
	}
}

// @obligation AC-19
// TestAC19TheWaitLogsItsLineEveryHourAndNeverStops proves the wait logs one line naming the set-up address at start
// and after each further hour, never the key or the digest, does not stop on its own, ends only with its context, and
// each try is logged by caller and time only.
func TestAC19TheWaitLogsItsLineEveryHourAndNeverStops(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := r.page.ProofKey()(ctx)
		done <- err
	}()
	line := "connector: waiting for the enrolment key on " + Path + " at this server's public address; open it and " +
		"paste the key once\n"
	for hours := 1; hours <= 3; hours++ {
		if slept := <-r.clock.asleep; slept != WaitEvery {
			t.Fatalf("the wait slept %s, want an hour", slept)
		}
		if got := strings.Count(r.log.String(), line); got != hours {
			t.Fatalf("after %d hours the waiting line was logged %d times: %q", hours-1, got, r.log.String())
		}
		select {
		case err := <-done:
			t.Fatalf("the wait stopped on its own: %v", err)
		default:
		}
		r.clock.tick <- struct{}{}
	}
	<-r.clock.asleep
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("a stopped wait gave %v", err)
	}
	r.post("192.0.2.44:5555", otherKey)
	attempt := "connector: 1 refused set-up attempts since the last count, the last from 192.0.2.44 at " +
		r.clock.Now().UTC().Format(time.RFC3339) + "\n"
	if !strings.HasSuffix(r.log.String(), attempt) || leaks(r.log.String(), otherKey) ||
		leaks(r.log.String(), theKey) {
		t.Fatalf("the try was not logged by caller and time only: %q", r.log.String())
	}
}

// @obligation AC-19
// TestAC19TheWaitingLineLinksTheOriginAndRefusalsAreCountedAMinute proves the waiting line links the page on
// BAORI_CONNECTOR_ORIGIN when it is set, and a flood of refused posts writes one counted line a minute, never a line
// per post, while the post that holds the key is logged by caller and time.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC19TheWaitingLineLinksTheOriginAndRefusalsAreCountedAMinute(t *testing.T) {
	env := baseEnv()
	env[OriginSetting] = "https://server.example:8443/"
	r, err := open(t, env, t.TempDir(), &egret.MemoryStore{})
	if err != nil {
		t.Fatalf("the set-up page did not open: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	go func() { _, _ = r.page.ProofKey()(ctx) }()
	<-r.clock.asleep
	cancel()
	if !strings.Contains(r.log.String(), "waiting for the enrolment key on https://server.example:8443"+Path+";") {
		t.Fatalf("the waiting line does not link the origin: %q", r.log.String())
	}
	for i := range 3 * PerPage {
		r.post("198.51.100."+strconv.Itoa(i%200)+":1", otherKey)
	}
	if got := strings.Count(r.log.String(), "refused set-up attempts"); got != 1 {
		t.Fatalf("a flood of refused posts wrote %d count lines, want 1: %q", got, r.log.String())
	}
	r.clock.add(time.Minute)
	r.post("192.0.2.50:1", "short")
	if !strings.Contains(r.log.String(), "connector: "+strconv.Itoa(3*PerPage)+" refused set-up attempts since "+
		"the last count, the last from 192.0.2.50") {
		t.Fatalf("the next minute did not log the count: %q", r.log.String())
	}
	r.post("192.0.2.51:1", theKey)
	if !strings.Contains(r.log.String(), "connector: set-up attempt from 192.0.2.51 at ") ||
		leaks(r.log.String(), theKey) || leaks(r.log.String(), otherKey) {
		t.Fatalf("the post that held the key was not logged by caller and time only: %q", r.log.String())
	}
	fallback := Path + " at this server's public address"
	if linkOf("not a url %zz") != fallback || linkOf("http://plain.example") != fallback {
		t.Fatalf("a setting that is not an https origin was linked")
	}
}
