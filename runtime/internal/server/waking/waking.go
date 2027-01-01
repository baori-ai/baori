// Package waking answers a caller whose request meets a run database that is still waking from an idle pause. The door
// asks it after the caller is admitted and before anything is recorded, so a caller told to come back has started
// nothing, and sending the same request again can record nothing twice.
package waking

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Within is the longest a caller is held for a waking database. The front door of a cloud ends a call at 30 seconds, so
// the named answer leaves by 25.
const Within = 24 * time.Second

// RetryAfter is when a caller is told to ask again. A database that took longer than Within is nearly awake.
const RetryAfter = 10 * time.Second

// Rule names the answer, so a program can tell it from any other 503.
const Rule = "database-waking"

// Sentence is what the caller reads.
const Sentence = "The database is waking up after a quiet time, so nothing was started or changed. " +
	"Send the same request again in 10 seconds."

// Awake waits until the store can answer, for at most within, and gives an error when it still cannot.
type Awake func(ctx context.Context, within time.Duration) error

// Answer writes one refusal: its status, its sentence and more fields as name and value pairs.
type Answer func(w http.ResponseWriter, status int, sentence string, more ...string)

// Pass says whether the store is awake, holding the caller while it wakes. When it is not awake in time it writes the
// named answer and says false. A nil awake is a store that never sleeps.
func Pass(w http.ResponseWriter, r *http.Request, awake Awake, answer Answer, logger *slog.Logger) bool {
	if awake == nil {
		return true
	}
	err := awake(r.Context(), Within)
	if err == nil {
		return true
	}
	logger.Info("a call was told the database is waking", slog.String("route", r.Method+" "+r.URL.Path),
		slog.String("reason", err.Error()))
	w.Header().Set("Retry-After", strconv.Itoa(int(RetryAfter/time.Second)))
	answer(w, http.StatusServiceUnavailable, Sentence, "rule", Rule)
	return false
}

// Reads says whether an /api/ path reads or writes the run database. The list of agents, the workers and the reload
// come from the plans, and Pause, Stop and Emergency stop must never wait for a database.
func Reads(path string) bool {
	for _, free := range []string{"/api/agents", "/api/workers", "/api/reload", "/api/controls"} {
		if path == free || strings.HasPrefix(path, free+"/") {
			return false
		}
	}
	return true
}

type arrivedKey struct{}

// Arrived keeps when a call came in, so time spent waiting for the database counts against the time its caller waits.
func Arrived(next http.Handler, now func() time.Time) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), arrivedKey{}, now())))
	})
}

// Left is what is left at now of the longest a caller may wait, never under a second.
func Left(ctx context.Context, now time.Time, most time.Duration) time.Duration {
	at, known := ctx.Value(arrivedKey{}).(time.Time)
	if !known {
		return most
	}
	return max(time.Second, most-now.Sub(at))
}
