package subjects

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/jsonanswer"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// correctedEnvelope says the record was last written now by the person who corrected it, its field trusted.
func (s *Service) correctedEnvelope(envelope wire.Envelope, field, who string) wire.Envelope {
	envelope.Written = s.now().UTC()
	envelope.Run, envelope.Agent, envelope.AgentVersion = "", "", ""
	envelope.WrittenBy = who
	envelope.Learning = &wire.Learning{State: memory.StateApproved, Origin: string(hooks.OriginPerson)}
	envelope.Trust = maps.Clone(envelope.Trust)
	if envelope.Trust == nil {
		envelope.Trust = map[string]string{}
	}
	envelope.Trust[field] = wire.TrustTrusted
	return envelope
}

// serveCorrect reads a closed correction body, corrects the record, and audits it without either text.
func (s *Service) serveCorrect(w http.ResponseWriter, r *http.Request, who string, data []byte) {
	var c Correction
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&c) != nil || decoder.More() {
		jsonanswer.Write(w, http.StatusBadRequest,
			jsonanswer.Sentence("the request is not a subject's kind, id, record, text and the text you saw, and nothing else"))
		return
	}
	c.Who = who
	answer, err := s.Correct(r.Context(), c)
	s.audit(r.Context(), Audited{Action: actionCorrect, Who: who, Done: err == nil}, Asked{Kind: c.Kind, ID: c.ID})
	var changed *changedError
	if errors.As(err, &changed) {
		body := jsonanswer.Sentence(changed.Error())
		body["current"] = changed.current
		jsonanswer.Write(w, http.StatusConflict, body)
		return
	}
	jsonanswer.Answer(w, answer, err, statusOf)
}

// entryForgetter is a part that forgets every kept version of one entry, as the entry versions part does.
type entryForgetter interface {
	EraseEntry(ctx context.Context, ref hooks.EntryRef) (int, error)
}

// forgetVersions forgets every kept version of the corrected record, so its old text is in no store. It runs on every
// correction, the same text again included, so a correction sent again after a failure here finishes the work.
func (s *Service) forgetVersions(ctx context.Context, key wire.Key) error {
	for _, part := range s.parts() {
		forgetter, ok := part.(entryForgetter)
		if !ok {
			continue
		}
		if _, err := forgetter.EraseEntry(ctx, hooks.MemoryRef(key)); err != nil {
			return fmt.Errorf("the record is corrected, but %s could not forget its older versions; send the "+
				"correction again: %w", part.Name(), err)
		}
	}
	return nil
}
