package delivery_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

// switchable answers every request with the status it holds now.
func switchable(code *atomic.Int64) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(int(code.Load())) }
}

// failedBench is a bench whose receiver answers 404, so a delivery fails finally on its first attempt, with the status
// it answers held for the test to change.
func failedBench(t *testing.T) (*bench, *atomic.Int64) {
	t.Helper()
	code := &atomic.Int64{}
	code.Store(http.StatusNotFound)
	return newBench(t, switchable(code)), code
}

// failed ends a run and fires its first wake so its delivery fails finally against a 404 receiver.
func (b *bench) failed(runID string) {
	b.t.Helper()
	b.ended(runID, store.RunCompleted)
	b.fire(wakeName(runID, 1))
	if got := b.delivery(runID); got.State != store.DeliveryFailed {
		b.t.Fatalf("the delivery reads %+v, want failed", got)
	}
}

// resend posts the resend route for a run as the owner or not, with the body and query given.
func (b *bench) resend(runID string, owner bool, body, query string) *httptest.ResponseRecorder {
	route := b.wired.Handler.ResendRoute(func(*http.Request) (string, bool) { return "owner@example.test", owner })
	target := "/api/runs/" + runID + "/delivery/resend" + query
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, target, strings.NewReader(body))
	answer := httptest.NewRecorder()
	route.ServeHTTP(answer, request)
	return answer
}

// codeOf reads the code of a refused answer.
func codeOf(answer *httptest.ResponseRecorder) string {
	var refused map[string]string
	_ = json.Unmarshal(answer.Body.Bytes(), &refused)
	return refused["code"]
}

// @obligation SV-32
// @obligation AC-20
// @obligation SV-31
// @obligation AC-19
func TestAC20AnOwnerResendGoesOutWithTheSameDeliveryIDThroughTheKeyedWakeAndAudited(t *testing.T) {
	b, code := failedBench(t)
	runID := "run-owner-resend-0000000000000"
	b.failed(runID)
	answer := b.resend(runID, true, "", "")
	if answer.Code != http.StatusAccepted || strings.Contains(answer.Body.String(), testSecret) {
		t.Fatalf("the resend answered %d %s, want 202 holding no secret", answer.Code, answer.Body)
	}
	resend := delivery.MaxAttempts + 1
	once := b.recorder.Of(wakestest.VerbOnce)
	if last := once[len(once)-1].Wake; last.Name != wakeName(runID, resend) || !last.At.After(b.clock.Now()) {
		t.Fatalf("armed %+v, want %s once the resend's lease lapses", last, wakeName(runID, resend))
	}
	code.Store(http.StatusOK)
	b.clock.move(time.Minute)
	b.fire(wakeName(runID, resend))
	got := b.delivery(runID)
	ids := []string{b.recv.got[0].Header.Get(signing.DeliveryIDHeader), b.recv.got[1].Header.Get(signing.DeliveryIDHeader)}
	if got.State != store.DeliverySent || got.Attempts != resend || ids[0] != got.ID || ids[1] != ids[0] {
		t.Errorf("the run holds %+v after sends with ids %v, want sent at attempt %d under one id", got, ids, resend)
	}
	audited(t, b.logs.String())
}

// audited checks the log holds the resend's audit line naming who asked and when.
func audited(t *testing.T, logs string) {
	t.Helper()
	for _, part := range []string{`msg="delivery resend"`, "who=owner@example.test", "at=2026-11-28T09:00:00"} {
		if !strings.Contains(logs, part) {
			t.Errorf("the log %q has no audit line holding %s", logs, part)
		}
	}
}

// @obligation SV-32
// @obligation AC-20
func TestAC20AResendRoundFollowsTheLadderAndItsAttemptNumbersContinue(t *testing.T) {
	b, code := failedBench(t)
	runID := "run-resend-ladder-000000000000"
	b.failed(runID)
	code.Store(http.StatusInternalServerError)
	if answer := b.resend(runID, true, "", ""); answer.Code != http.StatusAccepted {
		t.Fatalf("the resend answered %d", answer.Code)
	}
	b.clock.move(time.Minute)
	b.fire(wakeName(runID, delivery.MaxAttempts+1))
	once := b.recorder.Of(wakestest.VerbOnce)
	next := once[len(once)-1].Wake
	if next.Name != wakeName(runID, delivery.MaxAttempts+2) || !next.At.Equal(b.clock.Now().Add(delivery.Ladder()[0])) {
		t.Errorf("armed %+v, want attempt %d after the ladder's first wait", next, delivery.MaxAttempts+2)
	}
	if got := b.delivery(runID); got.Attempts != delivery.MaxAttempts+2 || got.State != store.DeliveryPending {
		t.Errorf("the run holds %+v, want pending at attempt %d", got, delivery.MaxAttempts+2)
	}
}

// @obligation SV-32
// @obligation AC-20
func TestAC20ANonOwnerGets403ADeliveryNotFailedGets409AndABodyOrQueryIsRefused(t *testing.T) {
	b, code := failedBench(t)
	failedRun := "run-resend-refusals-failed-000"
	b.failed(failedRun)
	code.Store(http.StatusOK)
	sentRun := "run-resend-refusals-sent-00000"
	b.ended(sentRun, store.RunCompleted)
	b.fire(wakeName(sentRun, 1))
	pendingRun := "run-resend-refusals-pending-00"
	takesNone := delivery.CodeResendTakesNone
	b.ended(pendingRun, store.RunCompleted)
	rows := []struct {
		name, runID, body, query string
		owner                    bool
		status                   int
		code                     string
	}{
		{"not the owner", failedRun, "", "", false, http.StatusForbidden, delivery.CodeNotOwner},
		{"sent", sentRun, "", "", true, http.StatusConflict, delivery.CodeNotFailed},
		{"still pending", pendingRun, "", "", true, http.StatusConflict, delivery.CodeNotFailed},
		{"a body", failedRun, `{"url":"https://elsewhere.example"}`, "", true, http.StatusBadRequest, takesNone},
		{"a query", failedRun, "", "?url=https://elsewhere.example", true, http.StatusBadRequest, takesNone},
		{"no such run", "run-nobody-knows-000000000000", "", "", true, http.StatusNotFound, delivery.CodeNoRun},
	}
	for _, row := range rows {
		answer := b.resend(row.runID, row.owner, row.body, row.query)
		if answer.Code != row.status || codeOf(answer) != row.code {
			t.Errorf("%s: answered %d %s, want %d %s", row.name, answer.Code, codeOf(answer), row.status, row.code)
		}
	}
	if got := b.delivery(failedRun); got.State != store.DeliveryFailed || got.Attempts != 1 {
		t.Errorf("a refused resend changed the delivery to %+v", got)
	}
}

// resendAndFail resends a failed delivery and lets its round fail on its first attempt.
func (b *bench) resendAndFail(runID string) {
	b.t.Helper()
	answer := b.resend(runID, true, "", "")
	var resent delivery.Resent
	if err := json.Unmarshal(answer.Body.Bytes(), &resent); err != nil || answer.Code != http.StatusAccepted {
		b.t.Fatalf("the resend answered %d %s", answer.Code, answer.Body)
	}
	b.clock.move(time.Minute)
	b.fire(wakeName(runID, resent.Attempt))
}

// @obligation SV-32
// @obligation AC-21
func TestAC21AFourthResendIsRefusedResendLimitReached(t *testing.T) {
	b, _ := failedBench(t)
	runID := "run-resend-limit-0000000000000"
	b.failed(runID)
	for range delivery.ResendCap {
		b.resendAndFail(runID)
	}
	answer := b.resend(runID, true, "", "")
	if answer.Code != http.StatusConflict || codeOf(answer) != delivery.CodeResendLimit {
		t.Errorf("the fourth resend answered %d %s, want 409 resend_limit_reached", answer.Code, codeOf(answer))
	}
	if b.recv.hits() != 1+delivery.ResendCap {
		t.Errorf("the receiver got %d attempts, want %d", b.recv.hits(), 1+delivery.ResendCap)
	}
}

// @obligation SV-32
// @obligation AC-21
func TestAC21AResendWhileARoundRunsIsRefusedInProgressAndUsesNoResend(t *testing.T) {
	b, _ := failedBench(t)
	runID := "run-resend-in-progress-0000000"
	b.failed(runID)
	if answer := b.resend(runID, true, "", ""); answer.Code != http.StatusAccepted {
		t.Fatalf("the first resend answered %d", answer.Code)
	}
	for range 2 {
		if answer := b.resend(runID, true, "", ""); answer.Code != http.StatusConflict ||
			codeOf(answer) != delivery.CodeResendInProgress {
			t.Errorf("a resend while a round runs answered %d %s, want 409 resend_in_progress", answer.Code, codeOf(answer))
		}
	}
	b.clock.move(time.Minute)
	b.fire(wakeName(runID, delivery.MaxAttempts+1))
	b.resendAndFail(runID)
	b.resendAndFail(runID)
	if got := b.delivery(runID); got.Attempts != 3*delivery.MaxAttempts+1 || got.State != store.DeliveryFailed {
		t.Errorf("the run holds %+v, want the third resend used only after two refusals", got)
	}
}

// @obligation SV-32
// @obligation AC-21
func TestAC21AResendWhileTheLeaseIsHeldIsRefusedInProgress(t *testing.T) {
	b, _ := failedBench(t)
	runID := "run-resend-lease-held-00000000"
	b.failed(runID)
	lease := store.Lease{Scope: delivery.LeaseScope, Key: runID, Holder: "other", Until: b.clock.Now().Add(time.Minute)}
	if _, took, err := b.store.TakeLease(lease, b.clock.Now()); err != nil || !took {
		t.Fatal("could not hold the lease")
	}
	if answer := b.resend(runID, true, "", ""); codeOf(answer) != delivery.CodeResendInProgress {
		t.Errorf("answered %d %s, want 409 resend_in_progress", answer.Code, codeOf(answer))
	}
}

// barrierStore holds every lease taker until both resend requests have reached the store.
type barrierStore struct {
	store.Store
	arrived sync.WaitGroup
}

func (s *barrierStore) TakeLease(lease store.Lease, now time.Time) (store.Lease, bool, error) {
	s.arrived.Done()
	s.arrived.Wait()
	return s.Store.TakeLease(lease, now)
}

// @obligation SV-32
// @obligation AC-22
func TestAC22TwoConcurrentResendRequestsStartOneRound(t *testing.T) {
	b, _ := failedBench(t)
	runID := "run-resend-race-00000000000000"
	b.failed(runID)
	barrier := &barrierStore{Store: b.store}
	barrier.arrived.Add(2)
	b.rewire(barrier, b.read, secrets)
	results := make([]error, 2)
	var done sync.WaitGroup
	for i := range 2 {
		done.Go(func() { _, results[i] = b.wired.Handler.Resend(context.Background(), runID, "owner@example.test") })
	}
	done.Wait()
	started := 0
	for _, err := range results {
		switch {
		case err == nil:
			started++
		case !errors.Is(err, delivery.ErrResendInProgress):
			t.Errorf("a losing request got %v, want resend in progress", err)
		}
	}
	got := b.delivery(runID)
	if started != 1 || got.Attempts != delivery.MaxAttempts+1 || len(b.recorder.Of(wakestest.VerbOnce)) != 2 {
		t.Errorf("%d rounds started, the run holds %+v, want one round at attempt %d", started, got, delivery.MaxAttempts+1)
	}
}

// leaseBroken is a store whose lease taking fails.
type leaseBroken struct{ store.Store }

func (leaseBroken) TakeLease(store.Lease, time.Time) (store.Lease, bool, error) {
	return store.Lease{}, false, errBroken
}

func TestAResendTheStoreOrSchedulerCannotServeAnswersOneSentenceAndUsesNoResend(t *testing.T) {
	b, _ := failedBench(t)
	runID := "run-resend-broken-000000000000"
	b.failed(runID)
	broken := &brokenStore{Store: b.store}
	for _, over := range []store.Store{leaseBroken{b.store}, broken} {
		for _, loads := range []bool{true, false} {
			broken.loads, broken.updates = loads, !loads
			b.rewire(over, b.read, secrets)
			answer := b.resend(runID, true, "", "")
			if answer.Code != http.StatusInternalServerError || codeOf(answer) != delivery.CodeResendFailed ||
				strings.Contains(answer.Body.String(), "broken") {
				t.Errorf("answered %d %s, want 500 with the fixed sentence", answer.Code, answer.Body)
			}
		}
	}
	b.recorder.FailWith(func(wakestest.Call) error { return errBroken })
	b.rewire(b.store, b.read, secrets)
	if answer := b.resend(runID, true, "", ""); answer.Code != http.StatusInternalServerError {
		t.Errorf("a resend the scheduler cannot arm answered %d, want 500", answer.Code)
	}
	if got := b.delivery(runID); got.State != store.DeliveryFailed || got.Attempts != 1 {
		t.Errorf("a resend that did not start changed the delivery to %+v", got)
	}
}
