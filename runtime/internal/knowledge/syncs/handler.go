package syncs

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
)

// maxAsked bounds the body of a sync request.
const maxAsked = 4 << 10

// Refused is the sentence a caller without full access reads.
const Refused = "a knowledge sync needs the dev key in fakes mode or a key holding operator"

// Caller says whether a request's caller has full access.
type Caller func(r *http.Request) bool

// Asked is a sync request: the set, and for an apply the token and whether the go-ahead was given.
type Asked struct {
	Set     string `json:"set"`
	Token   string `json:"token,omitempty"`
	GoAhead bool   `json:"goAhead,omitempty"`
}

// Handler serves plan and apply, by the path value step, for callers with full access.
func Handler(s *Service, full Caller) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !full(r) {
			write(w, http.StatusForbidden, sentence(Refused))
			return
		}
		var asked Asked
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAsked))
		if err != nil || json.Unmarshal(data, &asked) != nil || asked.Set == "" {
			write(w, http.StatusBadRequest, sentence("the request names no knowledge set"))
			return
		}
		var answer any
		switch r.PathValue("step") {
		case "plan":
			answer, err = s.Plan(r.Context(), asked.Set)
		case "apply":
			answer, err = s.Apply(r.Context(), asked.Set, asked.Token, asked.GoAhead)
		default:
			write(w, http.StatusNotFound, sentence("a sync is planned, then applied"))
			return
		}
		if err != nil {
			write(w, statusOf(err), sentence(err.Error()))
			return
		}
		write(w, http.StatusOK, answer)
	})
}

func statusOf(err error) int {
	switch {
	case errors.Is(err, ErrUnknownSet):
		return http.StatusNotFound
	case errors.Is(err, ErrToken), errors.Is(err, knowledge.ErrSyncing):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func sentence(text string) map[string]string {
	return map[string]string{"error": text}
}

func write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
