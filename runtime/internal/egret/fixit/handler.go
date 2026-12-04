package fixit

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// body is all the route answers: the count, and whether the environment waits on a person (decision A-18 extends
// "the count and nothing else" by this one flag).
type body struct {
	FailedTries     int  `json:"failed_tries"`
	WaitingOnPerson bool `json:"waiting_on_person"`
}

// PersonWaits is a try counter that also knows whether an environment waits on a person; Counter is one. A counter
// without it never waits.
type PersonWaits interface {
	WaitingOnPerson(ctx context.Context, environment string) (bool, error)
}

// Handler serves GET /_baori/v1/environments/{environment}/fix-it: the failed-try count of one environment and
// whether the trust policy refused its last try, so it waits on a person, and nothing else, no name, message or step.
// It runs behind the per-caller limiter of the route, so a caller that asks more often than the limit is answered 429
// too-many-uploads. An environment that is not a name is not found. A count or wait that cannot be read is a 500.
func Handler(counter seams.TryCounter, limiter *chain.Limiter) http.Handler {
	route := chain.FixItRoute()
	return chain.Limit(route, limiter, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		environment := r.PathValue(route.Param)
		if !environmentPattern.MatchString(environment) {
			pages.NotFound(w, r)
			return
		}
		count, err := counter.Count(r.Context(), environment)
		waiting := false
		if waits, ok := counter.(PersonWaits); ok && err == nil {
			waiting, err = waits.WaitingOnPerson(r.Context(), environment)
		}
		if err != nil {
			http.Error(w, "The count could not be read. Try again in a moment.", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(body{FailedTries: count, WaitingOnPerson: waiting})
	}))
}

// Register mounts the route on a mux under its pattern.
func Register(mux *http.ServeMux, counter seams.TryCounter, limiter *chain.Limiter) {
	mux.Handle(chain.FixItPattern, Handler(counter, limiter))
}
