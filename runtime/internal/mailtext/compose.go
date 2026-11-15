// Package mailtext writes and reads the text of one mail message with the standard library only: a UTF-8 plain text
// RFC 5322 message composed from structured fields, and a fetched message read into its headers and its plain text.
// No caller hands it raw message text to send.
package mailtext

import (
	"bytes"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"regexp"
	"strings"
	"time"
)

// ErrHeader marks a header value the composer refuses: one holding a line break, or an address it cannot read.
var ErrHeader = errors.New("a header value cannot be written")

// Message is the structured fields of one message. ID is the operation id the Message-ID is made from.
type Message struct {
	From    string
	To      []string
	Cc      []string
	Subject string
	Body    string
	ID      string
	Date    time.Time
}

var idText = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

func breaks(value string) bool {
	return strings.ContainsAny(value, "\r\n")
}

func address(field, value string) (string, error) {
	if breaks(value) {
		return "", fmt.Errorf("%w: %s holds a line break", ErrHeader, field)
	}
	parsed, err := mail.ParseAddress(value)
	if err != nil || parsed.Name != "" || parsed.Address != value {
		return "", fmt.Errorf("%w: %s is not one plain address", ErrHeader, field)
	}
	return parsed.Address, nil
}

func addresses(field string, values []string) (string, error) {
	written := make([]string, 0, len(values))
	for _, value := range values {
		one, err := address(field, value)
		if err != nil {
			return "", err
		}
		written = append(written, one)
	}
	return strings.Join(written, ", "), nil
}

// headersOf checks every header value and gives the header lines in their fixed order.
func headersOf(m Message) ([][2]string, error) {
	from, err := address("From", m.From)
	if err != nil {
		return nil, err
	}
	to, err := addresses("To", m.To)
	if err != nil || to == "" {
		return nil, errors.Join(fmt.Errorf("%w: To needs at least one address", ErrHeader), err)
	}
	cc, err := addresses("Cc", m.Cc)
	if err != nil {
		return nil, err
	}
	if breaks(m.Subject) || !idText.MatchString(m.ID) {
		return nil, fmt.Errorf("%w: Subject holds a line break or the message id cannot be written", ErrHeader)
	}
	_, domain, _ := strings.Cut(from, "@")
	lines := [][2]string{
		{"From", from},
		{"To", to},
		{"Cc", cc},
		{"Subject", mime.QEncoding.Encode("utf-8", m.Subject)},
		{"Date", m.Date.Format(time.RFC1123Z)},
		{"Message-ID", "<" + m.ID + "@" + domain + ">"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=UTF-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	}
	return lines, nil
}

// Compose writes one UTF-8 plain text message with CRLF line ends, its body quoted-printable. A header value with a
// line break, or an address that is not one plain address, is refused and nothing is written.
func Compose(m Message) ([]byte, error) {
	lines, err := headersOf(m)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	for _, line := range lines {
		if line[1] != "" {
			out.WriteString(line[0] + ": " + line[1] + "\r\n")
		}
	}
	out.WriteString("\r\n")
	body := strings.ReplaceAll(strings.ReplaceAll(m.Body, "\r\n", "\n"), "\n", "\r\n")
	writer := quotedprintable.NewWriter(&out)
	_, _ = writer.Write([]byte(body))
	_ = writer.Close()
	return out.Bytes(), nil
}
