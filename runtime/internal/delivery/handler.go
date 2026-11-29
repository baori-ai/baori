package delivery

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// Handler runs one deliver-<run>-<n> wake. It is idempotent: under the run's delivery lease it re-reads the run and
// does nothing when the delivery is missing, already sent or failed, or on an attempt other than n; otherwise it sends
// once and advances the attempt in one write, arming the next wake first when it retries.
type Handler struct {
	store     store.Store
	table     func() (*entries.Table, error)
	secrets   func(name string) (string, bool)
	sender    Sender
	scheduler wakes.Scheduler
	now       func() time.Time
	logger    *slog.Logger
	holder    string
	calls     *atomic.Int64
}

// Handle runs the wake a name gives; an error leaves the delivery as it was, so the scheduler's retry runs it again.
func (h Handler) Handle(ctx context.Context, name string) error {
	runID, attempt, ok := wakes.DeliveryOf(name)
	if !ok {
		return nil
	}
	release, took, err := h.claim(runID, h.now().Add(leaseFor))
	if err != nil || !took {
		return err
	}
	defer release()
	run, due, err := h.due(runID, attempt)
	if err != nil || !due {
		return err
	}
	outcome, err := h.attempt(ctx, run)
	if err != nil {
		return err
	}
	return h.settle(ctx, run, outcome)
}

// claim takes the run's delivery lease until the time given, under a holder name of its own, and gives what lets it
// go. It says false, with no error, when another holder has it.
func (h Handler) claim(runID string, until time.Time) (func(), bool, error) {
	holder := h.holder + "-" + strconv.FormatInt(h.calls.Add(1), 10)
	lease := store.Lease{Scope: LeaseScope, Key: runID, Holder: holder, Until: until}
	if _, took, err := h.store.TakeLease(lease, h.now()); err != nil || !took {
		return nil, false, err
	}
	return func() { _, _ = h.store.FreeLease(LeaseScope, runID, holder) }, true, nil
}

// due re-reads a run and says whether attempt n of its delivery is the one still to send: pending at that attempt. A
// run that is gone is not due.
func (h Handler) due(runID string, attempt int) (store.Run, bool, error) {
	run, _, err := h.store.LoadRun(runID)
	if errors.Is(err, store.ErrNotFound) {
		return run, false, nil
	}
	if err != nil {
		return run, false, fmt.Errorf("reading run %s for its delivery: %w", runID, err)
	}
	return run, run.Delivery != nil && run.Delivery.State == store.DeliveryPending && run.Delivery.Attempts == attempt, nil
}

// attempt sends to the address as it is declared now, never a url kept on the run. A secret name under BAORI_ is
// refused here too, since a guard on Lambda never runs the start check.
func (h Handler) attempt(ctx context.Context, run store.Run) (Outcome, error) {
	table, err := h.table()
	if err != nil {
		return Outcome{}, fmt.Errorf("reading the entries for the delivery of run %s: %w", run.ID, err)
	}
	declared, found := table.Delivery(run.Delivery.Address)
	if !found {
		return stop(ClassRemoved), nil
	}
	if strings.HasPrefix(declared.Secret, reservedPrefix) {
		return stop(ClassSecret), nil
	}
	secret, set := h.secrets(declared.Secret)
	if !set || secret == "" {
		return stop(ClassSecret), nil
	}
	body, err := BodyOf(run, h.ended(run))
	if err != nil {
		return Outcome{}, err
	}
	return h.sender.Send(ctx, Attempt{
		Address: run.Delivery.Address, URL: declared.URL, Secret: secret, Previous: h.previous(declared, secret),
		ID: run.Delivery.ID, Body: body,
	}), nil
}

// previous reads the previous secret by name at send time while the address's rotation window is open, and gives
// empty when the window is shut, the name is reserved or unset, or it reads the same as the current secret.
func (h Handler) previous(declared entries.Delivery, current string) string {
	if !declared.Rotating(h.now()) || strings.HasPrefix(declared.PreviousSecret, reservedPrefix) {
		return ""
	}
	value, set := h.secrets(declared.PreviousSecret)
	if !set || value == current {
		return ""
	}
	return value
}

// ended is when the run ended: the time of its last event, or when it was created if it kept none.
func (h Handler) ended(run store.Run) time.Time {
	stream, err := h.store.Events(run.ID, 0)
	if err != nil || len(stream) == 0 {
		return run.Created
	}
	return stream[len(stream)-1].Timestamp.Time
}

// stepOf is where an attempt stands in its round of MaxAttempts, from 0: a resend starts a new round, so the ladder
// begins again at its first wait.
func stepOf(attempt int) int {
	return (attempt - 1) % MaxAttempts
}

// settle writes how the attempt ended: sent, the next attempt armed and counted, or failed with its sentence.
func (h Handler) settle(ctx context.Context, run store.Run, outcome Outcome) error {
	next := *run.Delivery
	now := h.now()
	var wait time.Duration
	switch {
	case outcome.Delivered:
		next.State, next.NextAt, next.LastFailure = store.DeliverySent, time.Time{}, ""
	case outcome.Retry && stepOf(next.Attempts) < MaxAttempts-1:
		wait = Ladder()[stepOf(next.Attempts)]
		at := now.Add(wait).UTC()
		if err := h.scheduler.Once(ctx, wakes.DeliveryWake(run.ID, next.Attempts+1, at)); err != nil {
			return fmt.Errorf("arming delivery attempt %d of run %s: %w", next.Attempts+1, run.ID, err)
		}
		next.Attempts, next.NextAt, next.LastFailure = next.Attempts+1, at, Sentence(next.Address, outcome)
	default:
		next.State, next.NextAt, next.LastFailure = store.DeliveryFailed, time.Time{}, Sentence(next.Address, outcome)
	}
	h.log(ctx, run, outcome, wait)
	written := run
	written.Delivery = &next
	if err := h.store.UpdateRun(written); err != nil {
		return fmt.Errorf("recording delivery attempt %d of run %s: %w", run.Delivery.Attempts, run.ID, err)
	}
	return nil
}

// log writes one line per attempt: run, delivery id, address name, attempt, outcome and next wait, never the url,
// the secret, the signature or a body.
func (h Handler) log(ctx context.Context, run store.Run, outcome Outcome, wait time.Duration) {
	result := "delivered"
	if !outcome.Delivered {
		result = outcome.classOf()
	}
	h.logger.LogAttrs(ctx, slog.LevelInfo, "delivery attempt", slog.String("runId", run.ID),
		slog.String("deliveryId", run.Delivery.ID), slog.String("address", run.Delivery.Address),
		slog.Int("attempt", run.Delivery.Attempts), slog.String("outcome", result), slog.Duration("nextWait", wait))
}
