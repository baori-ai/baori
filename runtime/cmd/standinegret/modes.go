package main

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

func (s *standIn) mode(w http.ResponseWriter, r *http.Request) {
	var ask struct {
		Mode     string  `json:"mode"`
		Image    *string `json:"image_digest"`
		Bundles  bool    `json:"bundles"`
		Release  string  `json:"release_bundle"`
		Approval string  `json:"approval_bundle"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, egret.MaxBody)).Decode(&ask)
	s.mu.Lock()
	defer s.mu.Unlock()
	if ask.Image != nil && !s.setImage(*ask.Image) {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			keyCode: "bad-image", keySentence: "set image_digest to sha256: and 64 lowercase hex characters, or none",
		})
		return
	}
	if ask.Bundles {
		if err := s.bundles.take(ask.Release, ask.Approval); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{keyCode: "bad-bundle", keySentence: err.Error()})
			return
		}
	}
	if ask.Mode == modeCaptured {
		s.reply = s.captured
		writeJSON(w, http.StatusOK, map[string]string{"mode": ask.Mode})
		return
	}
	config, err := s.setMode(ask.Mode)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{keyCode: "sign-failed", keySentence: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"mode": ask.Mode, "config_version": config})
}

// setImage sets the image digest the next documents name: a digest, or none for a release with a source target and
// no image. The caller holds the lock.
func (s *standIn) setImage(value string) bool {
	switch {
	case value == "none":
		s.docs.image.digest = ""
	case validDigest(value):
		s.docs.image.digest = value
	default:
		return false
	}
	return true
}

// setMode reads the bundle files again, so a compose test may write them after the stand-in starts, signs the mode's
// document naming the release bundle by its digest, and makes the reply the stand-in serves from now on. A bad file
// refuses the mode and leaves the current reply. The caller holds the lock.
func (s *standIn) setMode(mode string) (string, error) {
	if err := s.bundles.load(); err != nil {
		return "", err
	}
	s.docs.bundleRef, _ = s.bundles.reference()
	s.docs.heldRelease = s.bundles.payloadDigest()
	token, config, err := s.docs.forMode(mode)
	if err != nil {
		return "", err
	}
	s.reply = s.bundles.replyBody(token)
	if mode == modeGood && s.captured == nil {
		s.captured = s.reply
	}
	return config, nil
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
