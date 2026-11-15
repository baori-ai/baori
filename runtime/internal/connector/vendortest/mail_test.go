package vendortest_test

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/smtp"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

const fixtureHost = "mail.example.com"

func dialed(t *testing.T, fixture *vendortest.Mail, port string, secure bool) net.Conn {
	t.Helper()
	conn, err := fixture.Dial(context.Background(), "tcp", net.JoinHostPort(fixtureHost, port))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if !secure {
		return conn
	}
	secured := tls.Client(conn, trusting(fixture))
	if err := secured.HandshakeContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	return secured
}

func TestTheSMTPFixtureUpgradesSignsInAndRecordsADeliveryAndAnUnknownVerb(t *testing.T) {
	fixture := vendortest.NewMail(587, vendortest.MailScript{SMTP: vendortest.MailStartTLS}, fixtureHost)
	client, err := smtp.NewClient(dialed(t, fixture, "587", false), fixtureHost)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.StartTLS(trusting(fixture)); err != nil {
		t.Fatal(err)
	}
	_ = client.Auth(smtp.PlainAuth("", "user", "pass", fixtureHost))
	if client.Verify("ada@example.com") == nil {
		t.Fatal("an unknown verb is refused")
	}
	_ = client.Mail("sales@example.com")
	_ = client.Rcpt("ada@example.com")
	writer, _ := client.Data()
	_, _ = io.WriteString(writer, "Subject: hi\r\n\r\nhello\r\n")
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	_ = client.Quit()
	fixture.Wait()
	mailRecorded(t, fixture)
}

func mailRecorded(t *testing.T, fixture *vendortest.Mail) {
	t.Helper()
	if auths := fixture.Auths(); len(auths) != 1 || !auths[0].TLS || auths[0].Password != "pass" {
		t.Fatalf("one sign-in over TLS, got %+v", auths)
	}
	if sent := fixture.Deliveries(); len(sent) != 1 || !strings.Contains(sent[0].Data, "hello") {
		t.Fatalf("one delivery, got %+v", sent)
	}
}

func TestTheSMTPFixtureCanRefuseTheUpgradeAndCloseOnAFailedHandshake(t *testing.T) {
	fixture := vendortest.NewMail(587,
		vendortest.MailScript{SMTP: vendortest.MailStartTLS, FailStartTLS: true}, fixtureHost)
	client, _ := smtp.NewClient(dialed(t, fixture, "587", false), fixtureHost)
	if client.StartTLS(&tls.Config{ServerName: fixtureHost, MinVersion: tls.VersionTLS12}) == nil {
		t.Fatal("the upgrade is refused")
	}
	plain := vendortest.NewMail(465,
		vendortest.MailScript{SMTP: vendortest.MailImplicit, IMAP: vendortest.MailImplicit}, fixtureHost)
	for _, port := range []string{"465", "993"} {
		conn := dialed(t, plain, port, false)
		_, _ = io.WriteString(conn, "not a handshake\r\n")
		_ = conn.Close()
	}
	plain.Wait()
	upgrading := vendortest.NewMail(587,
		vendortest.MailScript{SMTP: vendortest.MailStartTLS, IMAP: vendortest.MailStartTLS}, fixtureHost)
	for _, port := range []string{"587", "143"} {
		conn := dialed(t, upgrading, port, false)
		reader := bufio.NewReader(conn)
		_, _ = reader.ReadString('\n')
		command := map[string]string{"587": "STARTTLS\r\n", "143": "a1 STARTTLS\r\n"}[port]
		_, _ = io.WriteString(conn, command)
		_, _ = reader.ReadString('\n')
		_, _ = io.WriteString(conn, "garbage\r\n")
		_ = conn.Close()
	}
	upgrading.Wait()
}

type imapClient struct {
	t      *testing.T
	conn   net.Conn
	reader *bufio.Reader
}

func (c *imapClient) send(command string) string {
	c.t.Helper()
	_, _ = io.WriteString(c.conn, "a "+command+"\r\n")
	var got strings.Builder
	for {
		line, err := c.reader.ReadString('\n')
		got.WriteString(line)
		if err != nil || strings.HasPrefix(line, "a ") {
			return got.String()
		}
	}
}

func TestTheIMAPFixtureAnswersEachCommandAndRecordsEveryFlagChange(t *testing.T) {
	fixture := vendortest.NewMail(465, vendortest.MailScript{IMAP: vendortest.MailStartTLS}, fixtureHost)
	fixture.Store(1, "Subject: one\r\n\r\nbody\r\n")
	conn := dialed(t, fixture, "143", false)
	c := &imapClient{t: t, conn: conn, reader: bufio.NewReader(conn)}
	_, _ = c.reader.ReadString('\n')
	if !strings.Contains(c.send("CAPABILITY"), "STARTTLS") || !strings.Contains(c.send("STARTTLS"), "a OK") {
		t.Fatal("STARTTLS is offered and begins")
	}
	secured := tls.Client(conn, trusting(fixture))
	c.conn, c.reader = secured, bufio.NewReader(secured)
	steps := map[string]string{
		`LOGIN "u" "p"`: "a OK", `EXAMINE "INBOX"`: "READ-ONLY", "UID SEARCH ALL": "* SEARCH 1",
		"UID FETCH 1 (UID BODY.PEEK[])": "{22}", "UID FETCH 1 (BODY[])": "UID 1", "STORE 1 +FLAGS (\\Seen)": "a OK",
	}
	for _, command := range []string{
		`LOGIN "u" "p"`, `EXAMINE "INBOX"`, "UID SEARCH ALL",
		"UID FETCH 1 (UID BODY.PEEK[])", "UID FETCH 1 (BODY[])", "STORE 1 +FLAGS (\\Seen)",
	} {
		if got := c.send(command); !strings.Contains(got, steps[command]) {
			t.Fatalf("%s answered %q", command, got)
		}
	}
	_ = c.send("LOGOUT")
	fixture.Wait()
	if flagged := fixture.Flagged(); len(flagged) != 2 {
		t.Fatalf("a BODY[] fetch and a STORE change flags, got %v", flagged)
	}
	if len(fixture.Commands()) != 8 || fixture.Auths()[0].Username != "u" {
		t.Fatalf("every command but LOGIN is recorded, got %v", fixture.Commands())
	}
}

func TestTheIMAPFixtureCanRefuseTheUpgradeAndTheSignIn(t *testing.T) {
	fixture := vendortest.NewMail(465,
		vendortest.MailScript{IMAP: vendortest.MailPlain, FailStartTLS: true, RefuseSignIn: true}, fixtureHost)
	conn := dialed(t, fixture, "143", false)
	c := &imapClient{t: t, conn: conn, reader: bufio.NewReader(conn)}
	_, _ = c.reader.ReadString('\n')
	if strings.Contains(c.send("CAPABILITY"), "STARTTLS") || !strings.Contains(c.send("STARTTLS"), "a NO") {
		t.Fatal("a plaintext server offers no STARTTLS and refuses it")
	}
	if !strings.Contains(c.send(`LOGIN "u" "p"`), "a NO") {
		t.Fatal("the sign-in is refused")
	}
	_ = conn.Close()
	fixture.Wait()
}

func trusting(fixture *vendortest.Mail) *tls.Config {
	return &tls.Config{RootCAs: fixture.Roots(), ServerName: fixtureHost, MinVersion: tls.VersionTLS12}
}
