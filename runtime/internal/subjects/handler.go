package subjects

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// maxAsked bounds the body of a show or erase request.
const maxAsked = 4 << 10

// Refused is the sentence a caller without full access reads.
const Refused = "showing or erasing a subject needs the dev key in fakes mode or a key holding operator"

// Handler serves show and erase for callers that pass allowed. The path value action is show or erase.
func Handler(s *Service, allowed func(*http.Request) bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r) {
			write(w, http.StatusForbidden, sentence(Refused))
			return
		}
		var asked Asked
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAsked))
		if err != nil || json.Unmarshal(data, &asked) != nil {
			write(w, http.StatusBadRequest, sentence("the request is not a subject's kind and id"))
			return
		}
		var answer any
		switch r.PathValue("action") {
		case "show":
			answer, err = s.Show(r.Context(), asked)
		case "erase":
			answer, err = s.Erase(r.Context(), asked)
		default:
			write(w, http.StatusNotFound, sentence("a subject can be shown or erased"))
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
	case errors.Is(err, ErrAsked):
		return http.StatusBadRequest
	case errors.Is(err, ErrNoKey):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func sentence(text string) map[string]string {
	return map[string]string{"error": text}
}
