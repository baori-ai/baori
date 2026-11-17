package vendortest_test

import (
	"bufio"
	"encoding/base64"
	"io"
	"net/textproto"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

const goodToken = "good"

func initial(token string) string {
	return base64.StdEncoding.EncodeToString([]byte("user=ada@example.com\x01auth=Bearer " + token + "\x01\x01"))
}

func smtpSaid(t *testing.T, text *textproto.Conn, line string) string {
	t.Helper()
	if err := text.PrintfLine("%s", line); err != nil {
		t.Fatal(err)
	}
	answer, err := text.ReadLine()
	if err != nil {
		t.Fatal(err)
	}
	return answer
}

func TestTheSMTPFixtureAnswersXOAUTH2WithAndWithoutTheInitialResponse(t *testing.T) {
	script := vendortest.MailScript{SMTP: vendortest.MailImplicit, Tokens: []string{goodToken}}
	fixture := vendortest.NewMail(465, script, fixtureHost)
	text := textproto.NewConn(dialed(t, fixture, "465", true))
	_, _ = text.ReadLine()
	if got := smtpSaid(t, text, "AUTH XOAUTH2 "+initial(goodToken)); !strings.HasPrefix(got, "235") {
		t.Fatalf("want the token accepted, got %q", got)
	}
	if got := smtpSaid(t, text, "AUTH XOAUTH2"); got != "334 " {
		t.Fatalf("want an empty challenge, got %q", got)
	}
	if got := smtpSaid(t, text, initial("bad")); !strings.HasPrefix(got, "334 eyJ") {
		t.Fatalf("want an error challenge, got %q", got)
	}
	if got := smtpSaid(t, text, ""); !strings.HasPrefix(got, "535") {
		t.Fatalf("want the refusal after the empty answer, got %q", got)
	}
	_ = smtpSaid(t, text, "QUIT")
	fixture.Wait()
	auths := fixture.Auths()
	if len(auths) != 2 || auths[0].Password != goodToken || auths[1].Password != "bad" || auths[0].Mechanism != "XOAUTH2" {
		t.Fatalf("want both sign-ins recorded with their tokens, got %+v", auths)
	}
}

func TestTheSMTPFixtureNamesATenantWithSMTPAuthOffAndEndsOnABrokenExchange(t *testing.T) {
	off := vendortest.NewMail(465, vendortest.MailScript{SMTP: vendortest.MailImplicit, TenantAuthOff: true}, fixtureHost)
	text := textproto.NewConn(dialed(t, off, "465", true))
	_, _ = text.ReadLine()
	if got := smtpSaid(t, text, "AUTH XOAUTH2 "+initial(goodToken)); !strings.Contains(got, "5.7.139") {
		t.Fatalf("want the tenant refusal, got %q", got)
	}
	_ = text.Close()
	off.Wait()
	for _, first := range []string{"AUTH XOAUTH2", "AUTH XOAUTH2 " + initial("bad")} {
		broken := vendortest.NewMail(465, vendortest.MailScript{SMTP: vendortest.MailImplicit}, fixtureHost)
		conn := dialed(t, broken, "465", true)
		text = textproto.NewConn(conn)
		_, _ = text.ReadLine()
		_ = smtpSaid(t, text, first)
		_ = conn.Close()
		broken.Wait()
	}
}

func write(c *imapClient, line string) {
	_, _ = io.WriteString(c.conn, line+"\r\n")
}

func TestTheIMAPFixtureAnswersAuthenticateXOAUTH2AndRecordsNoTokenAsACommand(t *testing.T) {
	script := vendortest.MailScript{IMAP: vendortest.MailImplicit, Tokens: []string{goodToken}}
	fixture := vendortest.NewMail(465, script, fixtureHost)
	conn := dialed(t, fixture, "993", true)
	c := &imapClient{t: t, conn: conn, reader: bufio.NewReader(conn)}
	_, _ = c.reader.ReadString('\n')
	if !strings.Contains(c.send("CAPABILITY"), "AUTH=XOAUTH2") ||
		!strings.Contains(c.send("AUTHENTICATE XOAUTH2 "+initial(goodToken)), "a OK") {
		t.Fatal("want XOAUTH2 offered and the token accepted")
	}
	write(c, "a AUTHENTICATE XOAUTH2 "+initial("bad"))
	if line, _ := c.reader.ReadString('\n'); !strings.HasPrefix(line, "+ eyJ") {
		t.Fatalf("want an error challenge, got %q", line)
	}
	write(c, "")
	if line, _ := c.reader.ReadString('\n'); !strings.Contains(line, "a NO [AUTHENTICATIONFAILED]") {
		t.Fatalf("want the refusal, got %q", line)
	}
	write(c, "a AUTHENTICATE XOAUTH2 "+initial("bad"))
	_, _ = c.reader.ReadString('\n')
	_ = conn.Close()
	fixture.Wait()
	if strings.Contains(strings.Join(fixture.Commands(), " "), "AUTHENTICATE") || len(fixture.Auths()) != 3 {
		t.Fatalf("want sign-ins recorded and kept out of the commands, got %v", fixture.Commands())
	}
}
