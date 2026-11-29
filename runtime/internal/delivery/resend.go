package delivery

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/jsonanswer"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// ResendCap is the most times an owner may resend one run's delivery.
const ResendCap = 3

// The codes a refused resend answers with, beside its sentence.
const (
	CodeNotOwner         = "not_owner"
	CodeNoRun            = "run_not_found"
	CodeNotFailed        = "delivery_not_failed"
	CodeResendLimit      = "resend_limit_reached"
	CodeResendInProgress = "resend_in_progress"
	CodeResendTakesNone  = "resend_takes_nothing"
	CodeResendFailed     = "resend_not_started"
)

// The refusals of a resend. Each names the next step and never a url, a secret or a receiver's answer.
var (
	ErrNoRun     = errors.New("no run has that id; check the run id")
	ErrNotFailed = errors.New("the delivery of this run has not finally failed, so there is nothing to resend; " +
		"resend only a delivery that reads failed")
	ErrResendLimit = errors.New("this run's delivery was resent 3 times already, the most a run gets; " +
		"fix the receiver and start the run again")
	ErrResendInProgress = errors.New("a resend of this run's delivery is still running; wait for it to end, " +
		"then resend again if it fails")
)

// Resent is what a started resend answers: the run, the unchanged delivery id, which resend it is, the attempt its
// round starts at and when that attempt is due.
type Resent struct {
	RunID      string    `json:"runId"`
	DeliveryID string    `json:"deliveryId"`
	Resend     int       `json:"resend"`
	Attempt    int       `json:"attempt"`
	DueAt      time.Time `json:"dueAt"`
}

// resendsOf is how many resends a delivery at an attempt has used: resend r runs attempts r*MaxAttempts+1 onwards,
// so the attempt number alone holds the count and every round's wake names differ from the rounds before.
func resendsOf(attempt int) int {
	return (attempt - 1) / MaxAttempts
}

// Resend starts one more round of a finally failed delivery for the owner named. It takes the run's delivery lease,
// re-reads the run, and only when the delivery is failed with fewer than ResendCap resends used does it arm the next
// round's deliver wake and write the delivery pending at that round's first attempt, the count held in the attempt,
// in one write. The wake is due when the lease lapses, so it never finds the lease held by this resend. The same
// Baori-Delivery id goes out, through the ladder, and an audit line names who asked and when.
func (h Handler) Resend(ctx context.Context, runID, who string) (Resent, error) {
	now := h.now()
	at := now.Add(leaseFor)
	release, took, err := h.claim(runID, at)
	if err != nil {
		return Resent{}, fmt.Errorf("taking the delivery lease of run %s: %w", runID, err)
	}
	if !took {
		return Resent{}, ErrResendInProgress
	}
	defer release()
	run, _, err := h.store.LoadRun(runID)
	if errors.Is(err, store.ErrNotFound) {
		return Resent{}, ErrNoRun
	}
	if err != nil {
		return Resent{}, fmt.Errorf("reading run %s for its resend: %w", runID, err)
	}
	next, err := resendable(run.Delivery, at)
	if err != nil {
		return Resent{}, err
	}
	if err := h.scheduler.Once(ctx, wakes.DeliveryWake(runID, next.Attempts, at)); err != nil {
		return Resent{}, fmt.Errorf("arming the resend of run %s: %w", runID, err)
	}
	run.Delivery = &next
	if err := h.store.UpdateRun(run); err != nil {
		return Resent{}, fmt.Errorf("recording the resend of run %s: %w", runID, err)
	}
	resent := Resent{
		RunID: runID, DeliveryID: next.ID, Resend: resendsOf(next.Attempts), Attempt: next.Attempts, DueAt: at.UTC(),
	}
	h.audit(ctx, resent, next.Address, who, now)
	return resent, nil
}

// resendable checks a delivery may be resent and gives it pending at the next round's first attempt: failed, with
// fewer than ResendCap resends used. A pending one is a round still running once a resend started it.
func resendable(held *store.Delivery, at time.Time) (store.Delivery, error) {
	if held == nil || held.State == "" || held.State == store.DeliverySent {
		return store.Delivery{}, ErrNotFailed
	}
	used := resendsOf(held.Attempts)
	switch {
	case held.State == store.DeliveryPending && used > 0:
		return store.Delivery{}, ErrResendInProgress
	case held.State != store.DeliveryFailed:
		return store.Delivery{}, ErrNotFailed
	case used >= ResendCap:
		return store.Delivery{}, ErrResendLimit
	}
	next := *held
	next.State, next.Attempts, next.NextAt, next.LastFailure = store.DeliveryPending, (used+1)*MaxAttempts+1, at.UTC(), ""
	return next, nil
}

// audit writes the one structured line a resend leaves: who asked, when, the run, the delivery id, the address name,
// which resend and the attempt it starts at, never a url or a secret.
func (h Handler) audit(ctx context.Context, resent Resent, address, who string, at time.Time) {
	h.logger.LogAttrs(ctx, slog.LevelInfo, "delivery resend", slog.String("audit", "delivery.resend"),
		slog.String("who", who), slog.Time("at", at.UTC()), slog.String("runId", resent.RunID),
		slog.String("deliveryId", resent.DeliveryID), slog.String("address", address),
		slog.Int("resend", resent.Resend), slog.Int("attempt", resent.Attempt))
}

// ResendPattern is the owner's resend route: the run id in the path and nothing else, no body and no query, so a
// resend can change neither where the outcome goes nor what it says.
const ResendPattern = "POST /api/runs/{id}/delivery/resend"

// Caller names who sent a request and says whether that caller is the owner.
type Caller func(r *http.Request) (who string, owner bool)

// ResendRoute serves ResendPattern for the owner the caller names, behind the guard's owner check: 202 with the
// resend started; 403 for a caller who is not the owner; 400 for a body or a query; 404 for no such run; 409 with
// delivery_not_failed, resend_limit_reached or resend_in_progress. No answer carries a url or a secret.
func (h Handler) ResendRoute(caller Caller) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(ResendPattern, func(w http.ResponseWriter, r *http.Request) {
		who, owner := caller(r)
		if !owner {
			refuse(w, http.StatusForbidden, CodeNotOwner, "only the owner may resend a delivery; sign in as the owner")
			return
		}
		if r.URL.RawQuery != "" || carries(w, r) {
			refuse(w, http.StatusBadRequest, CodeResendTakesNone,
				"a resend takes no body and no query; post to the run's resend address with nothing else")
			return
		}
		resent, err := h.Resend(context.WithoutCancel(r.Context()), r.PathValue("id"), who)
		if err != nil {
			status, code, text := refusalOf(err)
			refuse(w, status, code, text)
			return
		}
		jsonanswer.Write(w, http.StatusAccepted, resent)
	})
	return mux
}

// carries says whether a request has a body, reading at most one byte of it. A server request always has one.
func carries(w http.ResponseWriter, r *http.Request) bool {
	n, _ := io.ReadFull(http.MaxBytesReader(w, r.Body, 1), make([]byte, 1))
	return n > 0
}

// refusalOf maps a resend error to its status, code and sentence; any other failure answers one fixed sentence.
func refusalOf(err error) (int, string, string) {
	switch {
	case errors.Is(err, ErrNoRun):
		return http.StatusNotFound, CodeNoRun, err.Error()
	case errors.Is(err, ErrNotFailed):
		return http.StatusConflict, CodeNotFailed, err.Error()
	case errors.Is(err, ErrResendLimit):
		return http.StatusConflict, CodeResendLimit, err.Error()
	case errors.Is(err, ErrResendInProgress):
		return http.StatusConflict, CodeResendInProgress, err.Error()
	}
	return http.StatusInternalServerError, CodeResendFailed, "the resend could not be started; try again shortly"
}

// refuse writes a refused resend: its sentence and its code.
func refuse(w http.ResponseWriter, status int, code, text string) {
	jsonanswer.Write(w, status, map[string]string{"error": text, "code": code})
}
