package mail

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/smtp"
	"net/textproto"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
)

// mechanism is the SASL mechanism a hosted sign-in's access token is sent with, after TLS only.
const mechanism = "XOAUTH2"

// providerMicrosoft is the hosted sign-in of Microsoft 365, whose SMTP AUTH a tenant setting can turn off.
const providerMicrosoft = "microsoft365"

// errTokenRefused marks an access token the mail server refused.
var errTokenRefused = errors.New("the mail server refused the access token")

// hostedSignIn is the per-person sign-in a mail connection on a hosted sign-in uses: the guard's custody, the run's
// tenant and person, and the access token now held.
type hostedSignIn struct {
	tokens connector.Tokens
	tenant string
	actor  string
	token  string
}

// signInOf takes the access token of the run's person from the guard's custody, for a connection that names a hosted
// sign-in. A connection that names none gives nil and reads its username and password.
func (s *session) signInOf(ctx context.Context, connection connections.Connection) error {
	if s.mail.Provider == "" {
		return nil
	}
	if connection.SignIn == nil || connection.SignIn.Kind != connections.SignInPerson || s.e.Source.Tokens == nil {
		return fmt.Errorf("%w: connection %s signs in on the %s sign-in and this guard holds no sign-ins; set %s "+
			"and run it live with a durable store", connector.ErrSignIn, s.connection, s.mail.Provider,
			"BAORI_MEMORY_KEY")
	}
	tenant, actor := connector.ActorOf(ctx)
	s.hosted = &hostedSignIn{tokens: s.e.Source.Tokens, tenant: tenant, actor: actor}
	token, err := s.hosted.tokens.Token(ctx, s.connection, tenant, actor)
	if err != nil {
		return err
	}
	s.keep(token)
	return nil
}

// keep holds a token and the forms it is sent in among the secrets, so no answer, error or log holds one.
func (s *session) keep(token string) {
	s.hosted.token = token
	raw := xoauth2(s.mail.From, token)
	at := len(s.secrets)
	s.secrets[fmt.Sprintf("%s access token %d", s.connection, at)] = token
	s.secrets[fmt.Sprintf("%s xoauth2 %d", s.connection, at)] = raw
	s.secrets[fmt.Sprintf("%s xoauth2 base64 %d", s.connection, at)] = base64.StdEncoding.EncodeToString([]byte(raw))
}

// renew asks custody once for a new token after the server refused the one sent.
func (s *session) renew(ctx context.Context) error {
	token, err := s.hosted.tokens.Renew(ctx, s.connection, s.hosted.tenant, s.hosted.actor, s.hosted.token)
	if err != nil {
		return stated(err)
	}
	s.keep(token)
	return nil
}

// refused is the sign-in sentence after the server refused the renewed token too.
func (s *session) refused() error {
	refusal := s.hosted.tokens.Refuse(s.connection, s.hosted.tenant, s.hosted.actor)
	return stated(fmt.Errorf("%w: %w", connector.ErrSignIn, refusal))
}

// xoauth2 is the SASL XOAUTH2 initial client response before base64: the user, then the bearer token, each ended by
// Control-A, and one more Control-A.
func xoauth2(user, token string) string {
	return "user=" + user + "\x01auth=Bearer " + token + "\x01\x01"
}

// xoauthAuth sends XOAUTH2 on net/smtp: with the initial response, as Google documents, or after the server's empty
// challenge, as Microsoft documents. An error challenge is answered empty, so the server ends the exchange.
type xoauthAuth struct {
	raw     string
	initial bool
	sent    bool
}

// Start refuses a session without TLS, so the token is never sent in the clear.
func (a *xoauthAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS {
		return "", nil, errors.New("the SMTP session is not encrypted, so the token is not sent")
	}
	if a.initial {
		a.sent = true
		return mechanism, []byte(a.raw), nil
	}
	return mechanism, nil, nil
}

// Next answers the server's challenge.
func (a *xoauthAuth) Next(_ []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if a.sent {
		return []byte{}, nil
	}
	a.sent = true
	return []byte(a.raw), nil
}

// smtpSignedIn opens the SMTP session and signs in: with the username and password, or with the person's token over
// XOAUTH2, renewed once and sent once more on a new session when the server refuses it.
func (s *session) smtpSignedIn(ctx context.Context) (*smtp.Client, error) {
	client, err := s.smtpClient(ctx)
	if err != nil {
		return nil, err
	}
	if s.hosted == nil {
		if err := client.Auth(smtp.PlainAuth("", s.username, s.password, s.mail.SMTP.Host)); err != nil {
			_ = client.Close()
			return nil, stated(fmt.Errorf("%w: connection %s: the SMTP server refused the username and password: %w",
				connector.ErrSignIn, s.connection, err))
		}
		return client, nil
	}
	for renewed := false; ; renewed = true {
		auth := &xoauthAuth{raw: xoauth2(s.mail.From, s.hosted.token), initial: s.mail.Provider != providerMicrosoft}
		err := client.Auth(auth)
		if err == nil {
			return client, nil
		}
		_ = client.Close()
		if err := s.smtpRefusal(err, renewed); err != nil {
			return nil, err
		}
		if err := s.renew(ctx); err != nil {
			return nil, err
		}
		if client, err = s.smtpClient(ctx); err != nil {
			return nil, err
		}
	}
}

// smtpRefusal reads a refused SMTP sign-in: a Microsoft 365 tenant with SMTP AUTH turned off is named as the tenant
// setting it is, a refused token is renewed once and then refused, and any other failure ends the call.
func (s *session) smtpRefusal(err error, renewed bool) error {
	var answer *textproto.Error
	if !errors.As(err, &answer) || answer.Code < 500 {
		return stated(fmt.Errorf("connection %s: the SMTP server did not complete the sign-in: %w", s.connection,
			err))
	}
	text := strings.ToLower(answer.Msg)
	if s.mail.Provider == providerMicrosoft && (strings.Contains(text, "5.7.139") ||
		strings.Contains(text, "smtpclientauthentication")) {
		return stated(fmt.Errorf("%w: connection %s: the Microsoft 365 tenant has SMTP AUTH turned off, a tenant "+
			"setting, so nothing was sent. An Exchange admin turns it on for the organization (Set-TransportConfig "+
			"-SmtpClientAuthenticationDisabled $false, or the Exchange admin center's setting Turn off SMTP AUTH "+
			"protocol for your organization) or for this mailbox", connector.ErrSignIn, s.connection))
	}
	if renewed {
		return s.refused()
	}
	return nil
}

// signIn signs in on IMAP: LOGIN with the username and password, or AUTHENTICATE XOAUTH2 with the person's token,
// renewed once and sent once more when the server refuses it.
func (s *session) signIn(ctx context.Context, w *wire) error {
	if s.hosted == nil {
		return s.login(w)
	}
	for renewed := false; ; renewed = true {
		err := w.authenticate(base64.StdEncoding.EncodeToString([]byte(xoauth2(s.mail.From, s.hosted.token))))
		switch {
		case err == nil:
			return nil
		case !errors.Is(err, errTokenRefused):
			return stated(fmt.Errorf("connection %s: the IMAP server did not complete the sign-in: %w",
				s.connection, err))
		case renewed:
			return s.refused()
		}
		if err := s.renew(ctx); err != nil {
			return err
		}
	}
}

// authenticate sends AUTHENTICATE XOAUTH2 with its initial response and answers an error challenge empty, as the
// mechanism asks, so the server ends the exchange with its refusal.
func (w *wire) authenticate(initial string) error {
	w.tag++
	tag := fmt.Sprintf("b%d", w.tag)
	if _, err := io.WriteString(w.conn, tag+" AUTHENTICATE "+mechanism+" "+initial+"\r\n"); err != nil {
		return fmt.Errorf("%w: the sign-in could not be sent", errProtocol)
	}
	for {
		got, err := w.response()
		if err != nil {
			return err
		}
		if strings.HasPrefix(got.text, "+") {
			if _, err := io.WriteString(w.conn, "\r\n"); err != nil {
				return fmt.Errorf("%w: the sign-in could not be ended", errProtocol)
			}
			continue
		}
		if status, found := strings.CutPrefix(got.text, tag+" "); found {
			if strings.HasPrefix(status, "OK") {
				return nil
			}
			return errTokenRefused
		}
	}
}
