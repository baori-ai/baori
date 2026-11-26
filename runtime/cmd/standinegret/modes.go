package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// errNoCapture is a captured mode asked for before any good reply has been served to capture.
var errNoCapture = errors.New("no good reply has been served yet, so there is nothing to capture; serve good first")

// mode sets the reply the stand-in serves from now on. A mode with no name, or one the stand-in does not have, is
// refused with a sentence that names the modes; a captured mode before any good reply is refused too.
func (s *standIn) mode(w http.ResponseWriter, r *http.Request) {
	var ask struct {
		Mode string `json:"mode"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, egret.MaxBody)).Decode(&ask)
	s.mu.Lock()
	defer s.mu.Unlock()
	switch err := s.setMode(ask.Mode); {
	case errors.Is(err, errUnknownMode):
		writeJSON(w, http.StatusBadRequest, map[string]string{keyCode: "bad-mode", keySentence: err.Error()})
	case errors.Is(err, errNoCapture):
		writeJSON(w, http.StatusConflict, map[string]string{keyCode: "no-capture", keySentence: err.Error()})
	case err != nil:
		writeJSON(w, http.StatusInternalServerError, map[string]string{keyCode: "sign-failed", keySentence: err.Error()})
	default:
		writeJSON(w, http.StatusOK, map[string]string{"mode": ask.Mode})
	}
}

// setMode makes the mode's reply the one the stand-in serves. The first good reply is kept for the captured mode, which
// serves it again byte for byte. The caller holds the lock.
func (s *standIn) setMode(mode string) error {
	if mode == modeCaptured {
		if s.captured == nil {
			return errNoCapture
		}
		s.reply = s.captured
		return nil
	}
	reply, err := s.docs.forMode(mode)
	if err != nil {
		return err
	}
	body, _ := json.Marshal(reply) // a reply of strings and numbers always marshals
	s.reply = body
	if mode == modeGood && s.captured == nil {
		s.captured = body
	}
	return nil
}

// replayRequest offers the last accepted sync-call envelope again, as an attacker who captured it would: the ledger
// still holds its nonce, so it is refused with document-replay and counted.
func (s *standIn) replayRequest(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := s.connectorKey()
	refused := key == nil
	if !refused {
		_, _, err := egret.VerifySyncCall(*key, s.lastCall, s.environment, s.ledger, s.now())
		refused = err != nil
	}
	if refused {
		s.replays++
	}
	writeJSON(w, http.StatusOK, map[string]bool{"refused": refused})
}

func (s *standIn) status(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending, enrolled := s.registry.Enrolment(s.environment)
	writeJSON(w, http.StatusOK, map[string]any{
		"syncs": s.syncs, "observed": s.observed, "enrolled": enrolled, "confirmed": pending.Confirmed,
		"replays_refused": s.replays, "server_fingerprint": fingerprintOf(pending.PublicKey),
		"document_fingerprint": s.documentFP,
	})
}
