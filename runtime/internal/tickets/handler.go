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
)

// MaxBody is the most of a ticket answer the guard reads.
const MaxBody = 1 << 20

// ErrGone marks a ticket whose run no longer waits for anything on it: a finished or stopped run, or a step that
// is no slow tool. It answers a bare 404 like an unknown token.
var ErrGone = errors.New("the ticket answers nothing")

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

// The outcomes a ticket answer is recorded with.
const (
	OutcomeAccepted  = "accepted"
	OutcomeDuplicate = "already_received"
	OutcomeRefused   = "schema_refused"
	OutcomeExpired   = "expired"
)

// Handler takes POST /tickets/<token>. It logs the run, step, attempt and outcome of each answer, never the token.
func Handler(host Host, key []byte, now func() time.Time, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.URL.Path, Path)
		if r.Method != http.MethodPost || token == "" || strings.Contains(token, "/") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		ref, err := Open(key, token, now())
		if errors.Is(err, ErrExpired) {
			record(logger, ref, OutcomeExpired)
			reply(w, http.StatusGone, map[string]any{"error": ErrExpired.Error()})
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
		answer(w, logger, ref, host, payload)
	})
}

func answer(w http.ResponseWriter, logger *slog.Logger, ref Ref, host Host, payload any) {
	first, err := host.AnswerTicket(ref, payload)
	var refused *Refused
	switch {
	case errors.As(err, &refused):
		record(logger, ref, OutcomeRefused)
		reply(w, http.StatusUnprocessableEntity, map[string]any{"error": "answer_refused", "fields": refused.Fields})
	case errors.Is(err, ErrGone):
		w.WriteHeader(http.StatusNotFound)
	case err != nil:
		logger.Error("a ticket answer could not be taken", attrs(ref, slog.Any("error", err))...)
		w.WriteHeader(http.StatusInternalServerError)
	case !first:
		record(logger, ref, OutcomeDuplicate)
		reply(w, http.StatusOK, map[string]any{"status": OutcomeDuplicate})
	default:
		record(logger, ref, OutcomeAccepted)
		reply(w, http.StatusAccepted, map[string]any{"status": OutcomeAccepted})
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
