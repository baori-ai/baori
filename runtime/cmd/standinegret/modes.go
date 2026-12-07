package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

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
// serves it again byte for byte. The caller holds the lock. A reply of strings and numbers always marshals.
func (s *standIn) setMode(mode string) error {
	if mode == modeCaptured {
		if s.captured == nil {
			return errNoCapture
		}
		s.reply = s.captured
		return nil
	}
	s.docs.server = s.addressee()
	reply, err := s.docs.forMode(mode)
	if err != nil {
		return err
	}
	body, _ := json.Marshal(reply)
	s.reply = body
	if mode == modeGood && s.captured == nil {
		s.captured = body
	}
	return nil
}

// addressee is the server a statement is for, as Egret addresses it: the name the connector enrolled with, else its
// enrolled id, the server fingerprint as 64 lowercase hex characters with no spaces. Both are what the connector checks
// a statement's audience against, and both fit the audience server pattern of egret-statement.json. It is "" before a
// connector enrolled. The caller holds the lock.
func (s *standIn) addressee() string {
	if s.identity.Name != "" {
		return s.identity.Name
	}
	pending, _ := s.registry.Enrolment(s.environment)
	return strings.ReplaceAll(fingerprintOf(pending.PublicKey), " ", "")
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
		"document_fingerprint": s.documentFP, "server_origin": s.identity.Origin, "server_name": s.identity.Name,
		"licences": len(s.licences),
	})
}

// serverIdentity is the server origin and name a connector enrolled with; both are empty when it sent none.
type serverIdentity struct {
	Origin string
	Name   string
}

// identityFits says whether an enrol request's server origin and name have the contract's shape. A request with
// neither, as a connector before them sends, fits.
func identityFits(request egret.EnrolRequest) bool {
	if request.ServerOrigin == "" && request.ServerName == "" {
		return true
	}
	return egret.ValidServerIdentity(request.ServerOrigin, request.ServerName)
}

// setLicences sets the store licence envelopes every sync reply carries from now on, exactly as given: the stand-in
// only relays them, as Egret does, and never signs or checks one. An empty list stops carrying them. A list that is not
// envelope objects, or longer than a sync reply holds, is refused.
func (s *standIn) setLicences(w http.ResponseWriter, r *http.Request) {
	var ask struct {
		Licences []json.RawMessage `json:"licences"`
	}
	err := json.NewDecoder(io.LimitReader(r.Body, egret.MaxBody)).Decode(&ask)
	if err != nil || len(ask.Licences) > egret.MaxLicences || !allObjects(ask.Licences) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			keyCode: "bad-licences", keySentence: "send licences as a list of at most 64 DSSE envelope objects",
		})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.licences = ask.Licences
	writeJSON(w, http.StatusOK, map[string]int{"licences": len(ask.Licences)})
}

func allObjects(list []json.RawMessage) bool {
	for _, one := range list {
		trimmed := bytes.TrimSpace(one)
		if len(trimmed) == 0 || trimmed[0] != '{' {
			return false
		}
	}
	return true
}

// withLicences gives the reply with the licences the test set laid on it, or the reply unchanged when none are set.
// The caller holds the lock.
func (s *standIn) withLicences(reply []byte) ([]byte, error) {
	if len(s.licences) == 0 {
		return reply, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(reply, &fields); err != nil {
		return nil, err
	}
	fields["licences"], _ = json.Marshal(s.licences)
	return json.Marshal(fields)
}
