package mailtext

import (
	"errors"
	"strings"
	"testing"
)

const multipartMessage = "From: =?utf-8?b?QW5u?= <ann@example.com>\r\nTo: bob@example.com\r\n" +
	"Subject: Plan\r\nDate: Sun, 15 Nov 2026 09:00:00 +0000\r\n" +
	"Content-Type: multipart/mixed; boundary=outer\r\n\r\n" +
	"--outer\r\nContent-Type: multipart/alternative; boundary=inner\r\n\r\n" +
	"--inner\r\nContent-Type: text/html\r\n\r\n<p>html</p>\r\n" +
	"--inner\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
	"SGVsbG8g\r\nQm9i\r\n--inner--\r\n--outer--\r\n"

func TestAC4ReadMessageWalksMultipartAndDecodesTheTextPlainPart(t *testing.T) {
	read, err := ReadMessage([]byte(multipartMessage), 1000)
	if err != nil {
		t.Fatal(err)
	}
	if read.Text != "Hello Bob" || read.Truncated || read.Headers["from"] != "Ann <ann@example.com>" ||
		read.Headers["subject"] != "Plan" || read.Headers["cc"] != "" {
		t.Fatalf("the message read as %+v", read)
	}
}

func TestAC4ReadMessageDecodesQuotedPrintableAndCapsTheText(t *testing.T) {
	raw := "Subject: =?bad?x?y?=\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\ncaf=C3=A9 au lait"
	read, err := ReadMessage([]byte(raw), 4)
	if err != nil || read.Text != "caf" || !read.Truncated || read.Headers["subject"] != "=?bad?x?y?=" {
		t.Fatalf("the message read as %+v %v", read, err)
	}
	plain, err := ReadMessage([]byte("Subject: x\r\n\r\nplain"), 100)
	if err != nil || plain.Text != "plain" {
		t.Fatalf("a message with no type read as %+v %v", plain, err)
	}
}

func TestReadMessageGivesNoTextForAMessageWithNoPlainPart(t *testing.T) {
	raw := "Content-Type: text/html\r\n\r\n<p>x</p>"
	read, err := ReadMessage([]byte(raw), 100)
	if err != nil || read.Text != "" {
		t.Fatalf("an html-only message read as %+v %v", read, err)
	}
	empty := "Content-Type: multipart/mixed; boundary=b\r\n\r\n--b--\r\n"
	if read, err := ReadMessage([]byte(empty), 100); err != nil || read.Text != "" {
		t.Fatalf("an empty multipart read as %+v %v", read, err)
	}
}

func TestReadMessageRefusesWhatIsNotAMessage(t *testing.T) {
	for _, raw := range []string{
		"not a header line",
		"Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nbroken",
		"Content-Transfer-Encoding: base64\r\n\r\n!!!!",
	} {
		if _, err := ReadMessage([]byte(raw), 100); !errors.Is(err, ErrUnreadable) {
			t.Errorf("%q gave %v", strings.SplitN(raw, "\r\n", 2)[0], err)
		}
	}
}
