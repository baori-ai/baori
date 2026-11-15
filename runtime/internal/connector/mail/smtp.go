package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/mailtext"
)

// errNoUpgrade marks a server that does not offer the STARTTLS upgrade, so the connection is refused.
var errNoUpgrade = errors.New("the server does not offer STARTTLS, and the guard never sends mail without TLS")

func listOf(value any) []string {
	listed, _ := value.([]any)
	out := make([]string, 0, len(listed))
	for _, one := range listed {
		out = append(out, fmt.Sprint(one))
	}
	return out
}

func textOf(input map[string]any, field string) string {
	text, _ := input[field].(string)
	return text
}

// sendMail sends one message composed from the bound fields, from the connection's fixed address. It is never
// retried: once DATA was accepted and no answer to the message came, its outcome is unknown and the step parks. A
// definite permanent refusal of the message, a 5xx answer after it, is a stated failure, since nothing was accepted.
func sendMail(ctx context.Context, s *session, input map[string]any) (any, error) {
	operation := connector.OperationOf(ctx)
	message := mailtext.Message{
		From: s.mail.From, To: listOf(input["to"]), Cc: listOf(input["cc"]), Subject: textOf(input, fieldSubject),
		Body: textOf(input, "body"), ID: operation, Date: s.e.now().UTC(),
	}
	text, err := mailtext.Compose(message)
	if err != nil {
		return nil, stated(fmt.Errorf("connection %s: tool %s: %w", s.connection, s.grant, err))
	}
	client, err := s.smtpClient(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = client.Close() }()
	if err := s.envelope(client, append(message.To, message.Cc...)); err != nil {
		return nil, err
	}
	writer, err := client.Data()
	if err != nil {
		return nil, stated(fmt.Errorf("connection %s: the server refused the message before it was sent: %w",
			s.connection, err))
	}
	if _, err := writer.Write(text); err != nil {
		return nil, s.unknown(err)
	}
	if err := writer.Close(); err != nil {
		return nil, s.afterData(err)
	}
	_ = client.Quit()
	_, domain, _ := strings.Cut(s.mail.From, "@")
	return map[string]any{
		"id": "<" + operation + "@" + domain + ">", fieldFrom: s.mail.From, "to": message.To,
		fieldSubject: message.Subject, "sentAt": message.Date.Format(time.RFC3339),
	}, nil
}

// afterData reads the answer to a sent message: a definite permanent refusal is a stated failure, and anything else,
// a lost answer or a transient refusal, leaves the outcome unknown.
func (s *session) afterData(err error) error {
	var answer *textproto.Error
	if errors.As(err, &answer) && answer.Code >= 500 {
		return stated(fmt.Errorf("connection %s: tool %s: the SMTP server refused the message, so it was not sent: "+
			"%w", s.connection, s.grant, err))
	}
	return s.unknown(err)
}

func (s *session) unknown(err error) error {
	return fmt.Errorf("connection %s: tool %s sent the message and no answer to it came, so whether it was "+
		"delivered is unknown and it is not sent again: %w", s.connection, s.grant, err)
}

func (s *session) envelope(client *smtp.Client, recipients []string) error {
	if err := client.Auth(smtp.PlainAuth("", s.username, s.password, s.mail.SMTP.Host)); err != nil {
		return stated(fmt.Errorf("%w: connection %s: the SMTP server refused the username and password: %w",
			connector.ErrSignIn, s.connection, err))
	}
	if err := client.Mail(s.mail.From); err != nil {
		return stated(fmt.Errorf("connection %s: the SMTP server refused the sender %s: %w", s.connection,
			s.mail.From, err))
	}
	for _, recipient := range recipients {
		if err := client.Rcpt(recipient); err != nil {
			return stated(fmt.Errorf("connection %s: the SMTP server refused a recipient: %w", s.connection, err))
		}
	}
	return nil
}

// smtpClient opens the SMTP session with TLS complete: implicit TLS from the first byte, or a STARTTLS upgrade the
// server must offer and complete, verified against the declared host, before AUTH is sent.
func (s *session) smtpClient(ctx context.Context) (*smtp.Client, error) {
	endpoint := s.mail.SMTP
	held, err := s.dial(ctx, endpoint, nil)
	if err != nil {
		return nil, err
	}
	s.deadline(ctx, held)
	client, err := smtp.NewClient(held, endpoint.Host)
	if err != nil {
		_ = held.Close()
		return nil, stated(fmt.Errorf("connection %s: the SMTP server at %s did not greet: %w", s.connection,
			endpoint.Host, err))
	}
	if _, secured := held.(*tls.Conn); secured {
		return client, nil
	}
	if ok, _ := client.Extension("STARTTLS"); !ok {
		_ = client.Close()
		return nil, stated(fmt.Errorf("connection %s: %s: %w", s.connection, endpoint.Host, errNoUpgrade))
	}
	if err := client.StartTLS(s.tlsConfig(endpoint.Host)); err != nil {
		_ = client.Close()
		return nil, stated(fmt.Errorf("%w: connection %s: the STARTTLS upgrade with %s did not complete, so "+
			"nothing was sent: %w", connections.ErrFenced, s.connection, endpoint.Host, err))
	}
	return client, nil
}
