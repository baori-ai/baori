package mailtext

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func sample() Message {
	return Message{
		From: "ann@example.com", To: []string{"robin@example.com"}, Cc: []string{"sam@example.com"},
		Subject: "Grüße", Body: "Line one\nLine two = café", ID: "op_0a1b",
		Date: time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC),
	}
}

func TestAC7ComposeWritesAPlainTextMessageWithEveryHeaderFromTheFields(t *testing.T) {
	written, err := Compose(sample())
	if err != nil {
		t.Fatal(err)
	}
	text := string(written)
	for _, want := range []string{
		"From: ann@example.com\r\n", "To: robin@example.com\r\n", "Cc: sam@example.com\r\n",
		"Subject: =?utf-8?q?Gr=C3=BC=C3=9Fe?=\r\n", "Date: Sun, 15 Nov 2026 09:00:00 +0000\r\n",
		"Message-ID: <op_0a1b@example.com>\r\n", "Content-Type: text/plain; charset=UTF-8\r\n",
		"\r\n\r\nLine one\r\nLine two =3D caf=C3=A9",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the message lacks %q:\n%s", want, text)
		}
	}
	read, err := ReadMessage(written, 1000)
	if err != nil || read.Text != "Line one\r\nLine two = café" || read.Headers["subject"] != "Grüße" {
		t.Fatalf("the message read back as %+v %v", read, err)
	}
}

func TestAC7ComposeRefusesALineBreakInAnyHeaderValue(t *testing.T) {
	for name, change := range map[string]func(*Message){
		"subject":  func(m *Message) { m.Subject = "Hi\r\nBcc: x@example.com" },
		"to":       func(m *Message) { m.To = []string{"a@example.com\nBcc: x@example.com"} },
		"cc":       func(m *Message) { m.Cc = []string{"Robin <robin@example.com>"} },
		"from":     func(m *Message) { m.From = "ann@example.com\r\n" },
		"no to":    func(m *Message) { m.To = nil },
		"bad id":   func(m *Message) { m.ID = "op 1" },
		"bad from": func(m *Message) { m.From = "not an address" },
	} {
		message := sample()
		change(&message)
		if written, err := Compose(message); !errors.Is(err, ErrHeader) || written != nil {
			t.Errorf("%s: gave %v", name, err)
		}
	}
}

func TestComposeLeavesOutAnEmptyCc(t *testing.T) {
	message := sample()
	message.Cc = nil
	written, err := Compose(message)
	if err != nil || strings.Contains(string(written), "Cc:") {
		t.Fatalf("an empty Cc was written: %v", err)
	}
}
