package signin

import (
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

// challenge is the S256 challenge of a verifier. The plain method is never sent.
func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// authorizeAddress is the vendor address a sign-in starts at: the declared scopes only, the state and the S256
// challenge, and the redirect address from the public address.
func (s *Service) authorizeAddress(connection, state, verifier string) string {
	declared, _ := s.signIn(connection)
	query := url.Values{
		"response_type": {"code"}, "client_id": {s.clientID(connection)}, "redirect_uri": {s.RedirectAddress()},
		"scope": {strings.Join(declared.Scopes, " ")}, "state": {state}, "code_challenge": {challenge(verifier)},
		"code_challenge_method": {"S256"}, "access_type": {"offline"}, "prompt": {"consent"},
	}
	joiner := "?"
	if strings.Contains(declared.Authorize, "?") {
		joiner = "&"
	}
	return declared.Authorize + joiner + query.Encode()
}

func (s *Service) setting(connection, name string) string {
	for _, read := range s.cfg.Table.Connections[connection].Env {
		if read.Setting == name {
			return s.cfg.Env(read.Key)
		}
	}
	return ""
}

func (s *Service) clientID(connection string) string {
	return s.setting(connection, "clientId")
}

func (s *Service) clientSecret(connection string) string {
	return s.setting(connection, "clientSecret")
}

// missing lists the declared scopes the vendor did not grant. An answer with no scope grants what was asked.
func missing(declared []string, granted string, given bool) []string {
	if !given {
		return nil
	}
	have := map[string]bool{}
	for _, scope := range strings.Fields(granted) {
		have[scope] = true
	}
	var lacking []string
	for _, scope := range declared {
		if !have[scope] {
			lacking = append(lacking, scope)
		}
	}
	return lacking
}

// grantedOf reads the token answer's scope field as the package declares it is written: comma-separated where it says
// so, else space-separated.
func grantedOf(declared connections.SignIn, granted string) string {
	if declared.GrantedScope != connections.ScopeComma {
		return granted
	}
	return strings.ReplaceAll(granted, ",", " ")
}
