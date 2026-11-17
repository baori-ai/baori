package vendortest

import (
	"encoding/base64"
	"slices"
	"strings"
)

// xoauthMechanism is the SASL mechanism a token sign-in names.
const xoauthMechanism = "XOAUTH2"

// xoauthError is the error challenge a refused token gets, Google's documented form: a JSON status, its schemes and
// the scope, base64 encoded.
func xoauthError() string {
	return base64.StdEncoding.EncodeToString(
		[]byte(`{"status":"401","schemes":"bearer","scope":"https://mail.google.com/"}`))
}

// xoauthAuth reads a SASL XOAUTH2 initial response into the sign-in it carries.
func xoauthAuth(protocol string, secure bool, encoded string) Auth {
	auth := Auth{Protocol: protocol, TLS: secure, Mechanism: xoauthMechanism}
	decoded, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	for _, part := range strings.Split(string(decoded), "\x01") {
		if user, ok := strings.CutPrefix(part, "user="); ok {
			auth.Username = user
		}
		if token, ok := strings.CutPrefix(part, "auth=Bearer "); ok {
			auth.Password = token
		}
	}
	return auth
}

// xoauth answers an SMTP AUTH XOAUTH2: the response read after an empty challenge when none came with the command,
// a tenant refusal when the script says SMTP AUTH is off, success for a token the script accepts, else an error
// challenge whose empty answer is refused.
func (s *smtpSession) xoauth(encoded string) {
	if encoded == "" {
		s.reply("334 ")
		line, err := s.text.ReadLine()
		if err != nil {
			s.stopped = true
			return
		}
		encoded = line
	}
	auth := xoauthAuth("smtp", s.secure, encoded)
	s.m.record(func(m *Mail) { m.auths = append(m.auths, auth) })
	switch {
	case s.script.TenantAuthOff:
		s.reply("535 5.7.139 Authentication unsuccessful, SmtpClientAuthentication is disabled for the Tenant.")
	case slices.Contains(s.script.Tokens, auth.Password):
		s.reply("235 2.7.0 Accepted")
	default:
		s.reply("334 " + xoauthError())
		if _, err := s.text.ReadLine(); err != nil {
			s.stopped = true
			return
		}
		s.reply("535 5.7.8 Username and Password not accepted")
	}
}

// authenticate answers an IMAP AUTHENTICATE XOAUTH2 with its initial response: OK for a token the script accepts,
// else an error challenge whose empty answer is refused.
func (s *imapSession) authenticate(tag, rest string) {
	_, encoded, _ := strings.Cut(rest, " ")
	auth := xoauthAuth("imap", s.secure, encoded)
	s.m.record(func(m *Mail) { m.auths = append(m.auths, auth) })
	if slices.Contains(s.script.Tokens, auth.Password) {
		s.write(tag + " OK AUTHENTICATE completed")
		return
	}
	s.write("+ " + xoauthError())
	if _, err := s.reader.ReadString('\n'); err != nil {
		s.stopped = true
		return
	}
	s.write(tag + " NO [AUTHENTICATIONFAILED] Invalid credentials (Failure)")
}
