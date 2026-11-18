package mail

import (
	"context"
	"errors"
	"io"
	"net"
	"net/smtp"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
)

type noTokens struct{ connector.Tokens }

func (noTokens) Token(context.Context, string, string, string) (string, error) {
	return "", errors.New("connection mail needs ada to sign in before it can be used")
}

func TestTD01M7HQ1AAC50TheTokenIsNeverSentOnASessionWithoutTLS(t *testing.T) {
	auth := &xoauthAuth{raw: "user=a\x01auth=Bearer planted\x01\x01", initial: true}
	if _, sent, err := auth.Start(&smtp.ServerInfo{Name: "mail.example.com"}); err == nil || sent != nil {
		t.Fatalf("want a session without TLS refused before the token, got %q %v", sent, err)
	}
	if next, err := auth.Next([]byte("235 ok"), false); next != nil || err != nil {
		t.Fatalf("want nothing more sent after success, got %q %v", next, err)
	}
}

func TestTD01M7HQ1AAC51ASignInThatBreaksOffIsAFailureNotARenewal(t *testing.T) {
	s := &session{connection: "mail", mail: connections.Mail{Provider: "gmail"}}
	if err := s.smtpRefusal(io.ErrUnexpectedEOF, false); err == nil ||
		!strings.Contains(err.Error(), "did not complete the sign-in") {
		t.Fatalf("want a broken SMTP sign-in named, got %v", err)
	}
	client, server := net.Pipe()
	_ = server.Close()
	s.hosted = &hostedSignIn{token: "planted"}
	if err := s.signIn(context.Background(), newWire(client, 1<<10)); err == nil ||
		!strings.Contains(err.Error(), "did not complete the sign-in") {
		t.Fatalf("want a broken IMAP sign-in named, got %v", err)
	}
	reader, writer := net.Pipe()
	go func() {
		buffer := make([]byte, 256)
		_, _ = writer.Read(buffer)
		_, _ = io.WriteString(writer, "+ challenge\r\n")
		_ = writer.Close()
	}()
	if err := newWire(reader, 1<<10).authenticate("x"); err == nil || errors.Is(err, errTokenRefused) {
		t.Fatalf("want an answer that breaks off after the challenge to fail, got %v", err)
	}
}

func TestTD01M7HQ1AAC50AConnectionWithNoPersonSignInOrNoTokenIsRefused(t *testing.T) {
	e := &Executor{Source: connector.Source{Tokens: noTokens{}}}
	s := &session{e: e, connection: "mail", mail: connections.Mail{Provider: "gmail"}, secrets: connector.Secrets{}}
	if err := s.signInOf(context.Background(), connections.Connection{}); !errors.Is(err, connector.ErrSignIn) {
		t.Fatalf("want a hosted connection with no person sign-in refused, got %v", err)
	}
	person := connections.Connection{SignIn: &connections.SignIn{Kind: connections.SignInPerson}}
	if err := s.signInOf(context.Background(), person); err == nil || !strings.Contains(err.Error(), "sign in") {
		t.Fatalf("want custody's sentence when there is no token, got %v", err)
	}
	s.mail.Provider, s.hosted = "", nil
	if err := s.signInOf(context.Background(), person); err != nil || s.hosted != nil {
		t.Fatalf("want a password connection left to its password, got %v", err)
	}
}
