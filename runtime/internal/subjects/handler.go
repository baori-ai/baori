package subjects

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/jsonanswer"

	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
)

// maxAsked bounds the body of a show, erase or correct request.
const maxAsked = 4 << 10

// Refused is the sentence a caller without personal-data reads, before any record is read.
const Refused = "showing, erasing or correcting a subject needs a key holding personal-data, " +
	"a signed-in person approvers.json marks with personalData, or the dev key in fakes mode"

// Caller names who sent a request and says whether that caller may handle personal data: a key holding
// personal-data, or the dev key in fakes mode. Operator never does.
type Caller func(r *http.Request) (who string, allowed bool)

// Handler serves show, erase and correct for callers that may handle personal data, and writes an audit record of
// each one it runs. The path value action is show, erase or correct.
func Handler(s *Service, caller Caller) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who, allowed := caller(r)
		if !allowed {
			jsonanswer.Write(w, http.StatusForbidden, jsonanswer.Sentence(Refused))
			return
		}
		action := r.PathValue("action")
		if action != actionShow && action != actionErase && action != actionCorrect {
			jsonanswer.Write(w, http.StatusNotFound, jsonanswer.Sentence("a subject can be shown, erased or corrected"))
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAsked))
		if err != nil {
			jsonanswer.Write(w, http.StatusBadRequest, jsonanswer.Sentence(tooLarge))
			return
		}
		if action == actionCorrect {
			s.serveCorrect(w, r, who, data)
			return
		}
		var asked Asked
		if json.Unmarshal(data, &asked) != nil {
			jsonanswer.Write(w, http.StatusBadRequest, jsonanswer.Sentence("the request is not a subject's kind and id"))
			return
		}
		asked.Who = who
		var answer any
		if action == actionShow {
			answer, err = s.Show(r.Context(), asked)
		} else {
			answer, err = s.Erase(r.Context(), asked)
		}
		s.audit(r.Context(), Audited{Action: action, Who: who, Done: err == nil}, asked)
		jsonanswer.Answer(w, answer, err, statusOf)
	})
}

// tooLarge is the sentence of a body over maxAsked.
const tooLarge = "the request is larger than 4 KiB; send the subject's kind and id, " +
	"and for a correction the record and its new text"

func statusOf(err error) int {
	switch {
	case errors.Is(err, ErrAsked), errors.Is(err, ErrNotMemory), errors.Is(err, ErrNotText):
		return http.StatusBadRequest
	case errors.Is(err, ErrNoRecord):
		return http.StatusNotFound
	case errors.Is(err, ErrNoKey), errors.Is(err, memorystep.ErrNoStore), errors.Is(err, ErrNoSalt),
		errors.Is(err, ErrChanged):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}
