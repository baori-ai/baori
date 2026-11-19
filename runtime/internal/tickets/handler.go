package tickets

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// keyError names what went wrong in a reply.
const keyError = "error"

// MaxBody is the most of a ticket answer the guard reads.
const MaxBody = 1 << 20

// ErrGone marks a ticket whose run no longer waits for anything on it: a finished or stopped run, or a step that
// is no slow tool. It answers a bare 404 like an unknown token.
var ErrGone = errors.New("the ticket answers nothing")

// ErrAnswered marks an answer that differs from the one its parked step already took: the first answer won.
var ErrAnswered = errors.New("the step was already answered, and the first answer won")

// Refused is an answer the tool's output schema refuses. It names the failing field paths and never a value.
type Refused struct {
	Fields []string
}

func (r *Refused) Error() string {
	return "the answer does not match the output schema at " + strings.Join(r.Fields, ", ")
}

// Host takes an answer that opened its ticket: it checks it against the tool's output schema, keeps the first and
// delivers it. It says whether this answer was the first.
type Host interface {
	AnswerTicket(ref Ref, payload any) (bool, error)
}

// Controlled is what a host under Pause, Stop and Emergency stop also does: say what the control in force does to a
// ticket answer that arrives.
type Controlled interface {
	TicketVerdict() (seams.Verdict, error)
}

// The outcomes a ticket answer is recorded with.
const (
	OutcomeStopped   = "stopped"
	OutcomeHeld      = "held"
	OutcomeAccepted  = "accepted"
	OutcomeDuplicate = "already_received"
	OutcomeAnswered  = "already_answered"
	OutcomeRefused   = "schema_refused"
	OutcomeExpired   = "expired"
)

// Handler takes POST /tickets/<token>. It logs the run, step, attempt and outcome of each answer, never the token.
func Handler(host Host, key []byte, now func() time.Time, logger *slog.Logger) http.Handler {
	return HandlerUnder(host, func() [][]byte { return [][]byte{key} }, now, logger)
}

// HandlerUnder is Handler over the ticket keys read on each answer, the current one first.
func HandlerUnder(host Host, keys func() [][]byte, now func() time.Time, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.URL.Path, Path)
		if r.Method != http.MethodPost || token == "" || strings.Contains(token, "/") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		ref, err := OpenUnder(keys(), token, now())
		if errors.Is(err, ErrExpired) {
			record(logger, ref, OutcomeExpired)
			reply(w, http.StatusGone, map[string]any{keyError: ErrExpired.Error()})
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		payload, status := bodyOf(w, r)
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		accepted, refusal := controlOf(host)
		if refusal != "" {
			record(logger, ref, OutcomeStopped)
			reply(w, http.StatusGone, map[string]any{keyError: OutcomeStopped, "message": refusal})
			return
		}
		answer(w, logger, ref, host, payload, accepted)
	})
}

// controlOf gives the status an accepted answer is told with, held under Emergency stop, and the sentence that
// refuses it under Stop. It is asked only after the token was opened, so a bad token never learns the control.
func controlOf(host Host) (string, string) {
	controlled, ok := host.(Controlled)
	if !ok {
		return OutcomeAccepted, ""
	}
	verdict, err := controlled.TicketVerdict()
	switch {
	case err != nil:
		return OutcomeHeld, ""
	case verdict.Outcome == seams.OutcomeRefuse:
		return "", verdict.Sentence
	case verdict.Outcome == seams.OutcomeHold:
		return OutcomeHeld, ""
	}
	return OutcomeAccepted, ""
}

func answer(w http.ResponseWriter, logger *slog.Logger, ref Ref, host Host, payload any, accepted string) {
	first, err := host.AnswerTicket(ref, payload)
	var refused *Refused
	switch {
	case errors.As(err, &refused):
		record(logger, ref, OutcomeRefused)
		reply(w, http.StatusUnprocessableEntity, map[string]any{keyError: "answer_refused", "fields": refused.Fields})
	case errors.Is(err, ErrGone):
		w.WriteHeader(http.StatusNotFound)
	case errors.Is(err, ErrRetryLater):
		logger.Warn("a ticket answer could not be checked now", attrs(ref, slog.Any(keyError, err))...)
		w.Header().Set("Retry-After", "5")
		w.WriteHeader(http.StatusServiceUnavailable)
	case errors.Is(err, ErrAnswered):
		record(logger, ref, OutcomeAnswered)
		reply(w, http.StatusConflict, map[string]any{keyError: OutcomeAnswered, "message": ErrAnswered.Error()})
	case err != nil:
		logger.Error("a ticket answer could not be taken", attrs(ref, slog.Any(keyError, err))...)
		w.WriteHeader(http.StatusInternalServerError)
	case !first:
		record(logger, ref, OutcomeDuplicate)
		reply(w, http.StatusOK, map[string]any{"status": OutcomeDuplicate})
	default:
		record(logger, ref, accepted)
		reply(w, http.StatusAccepted, map[string]any{"status": accepted})
	}
}

func bodyOf(w http.ResponseWriter, r *http.Request) (any, int) {
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || kind != "application/json" {
		return nil, http.StatusBadRequest
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBody))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return nil, http.StatusRequestEntityTooLarge
	}
	var payload any
	if err != nil || json.Unmarshal(data, &payload) != nil {
		return nil, http.StatusBadRequest
	}
	return payload, 0
}

func record(logger *slog.Logger, ref Ref, outcome string) {
	logger.Info("a ticket answer came", attrs(ref, slog.String("outcome", outcome))...)
}

func attrs(ref Ref, more ...any) []any {
	return append([]any{
		slog.String("runId", ref.RunID), slog.String("step", ref.Path),
		slog.Int("attempt", ref.Attempt), slog.Time("deadline", ref.Deadline),
	}, more...)
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
