package subjects

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/jsonanswer"

	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
)

// maxAsked bounds the body of a show or erase request.
const maxAsked = 4 << 10

// Refused is the sentence a caller without full access reads.
const Refused = "showing or erasing a subject needs the dev key in fakes mode or a key holding operator"

// Caller names who sent a request and says whether that caller has full access.
type Caller func(r *http.Request) (who string, full bool)

// Handler serves show and erase for callers with full access, and writes an audit record of each one it runs. The
// path value action is show or erase.
func Handler(s *Service, caller Caller) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who, full := caller(r)
		if !full {
			jsonanswer.Write(w, http.StatusForbidden, jsonanswer.Sentence(Refused))
			return
		}
		var asked Asked
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAsked))
		if err != nil || json.Unmarshal(data, &asked) != nil {
			jsonanswer.Write(w, http.StatusBadRequest, jsonanswer.Sentence("the request is not a subject's kind and id"))
			return
		}
		asked.Who = who
		action := r.PathValue("action")
		var answer any
		switch action {
		case actionShow:
			answer, err = s.Show(r.Context(), asked)
		case actionErase:
			answer, err = s.Erase(r.Context(), asked)
		default:
			jsonanswer.Write(w, http.StatusNotFound, jsonanswer.Sentence("a subject can be shown or erased"))
			return
		}
		s.audit(r.Context(), Audited{Action: action, Who: who, Done: err == nil}, asked)
		jsonanswer.Answer(w, answer, err, statusOf)
	})
}

func statusOf(err error) int {
	switch {
	case errors.Is(err, ErrAsked):
		return http.StatusBadRequest
	case errors.Is(err, ErrNoKey), errors.Is(err, memorystep.ErrNoStore), errors.Is(err, ErrNoSalt):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}
