package mailtext

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
)

// ErrUnreadable marks a fetched message the reader cannot read as a message.
var ErrUnreadable = errors.New("the message cannot be read")

// deepest is how many multipart levels the reader walks before it stops looking for the plain text.
const deepest = 5

// Read is one fetched message: the headers a person reads, decoded, and its plain text part, decoded and capped.
type Read struct {
	Headers   map[string]string
	Text      string
	Truncated bool
}

// ReadMessage reads one RFC 5322 message: its From, To, Cc, Subject and Date with encoded words decoded, and the first
// text/plain part found walking its multipart parts, quoted-printable or base64 decoded, at most limit bytes of it.
func ReadMessage(raw []byte, limit int) (Read, error) {
	message, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return Read{}, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	decoder := &mime.WordDecoder{}
	headers := map[string]string{}
	for _, name := range []string{"From", "To", "Cc", "Subject", "Date"} {
		if value := message.Header.Get(name); value != "" {
			decoded, decodeErr := decoder.DecodeHeader(value)
			if decodeErr != nil {
				decoded = value
			}
			headers[strings.ToLower(name)] = decoded
		}
	}
	text, err := plainText(textual(message.Header), message.Body, 0)
	if err != nil {
		return Read{}, err
	}
	capped, truncated := capText(text, limit)
	return Read{Headers: headers, Text: capped, Truncated: truncated}, nil
}

type part struct {
	media    string
	boundary string
	encoding string
}

type headered interface {
	Get(key string) string
}

func textual(header headered) part {
	media, params, err := mime.ParseMediaType(header.Get("Content-Type"))
	if err != nil {
		media = "text/plain"
	}
	return part{
		media: media, boundary: params["boundary"],
		encoding: strings.ToLower(strings.TrimSpace(header.Get("Content-Transfer-Encoding"))),
	}
}

func plainText(p part, body io.Reader, depth int) ([]byte, error) {
	switch {
	case strings.HasPrefix(p.media, "multipart/") && depth < deepest && p.boundary != "":
		return walk(multipart.NewReader(body, p.boundary), depth)
	case p.media == "text/plain":
		return decoded(p.encoding, body)
	}
	return nil, nil
}

func walk(reader *multipart.Reader, depth int) ([]byte, error) {
	for {
		next, err := reader.NextRawPart()
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
		}
		text, err := plainText(textual(next.Header), next, depth+1)
		if err != nil || text != nil {
			return text, err
		}
	}
}

func decoded(encoding string, body io.Reader) ([]byte, error) {
	switch encoding {
	case "quoted-printable":
		body = quotedprintable.NewReader(body)
	case "base64":
		body = base64.NewDecoder(base64.StdEncoding, body)
	}
	text, err := io.ReadAll(body)
	if err != nil {
		return nil, fmt.Errorf("%w: its text part cannot be decoded", ErrUnreadable)
	}
	return text, nil
}

func capText(text []byte, limit int) (string, bool) {
	if len(text) <= limit {
		return strings.ToValidUTF8(string(text), "\uFFFD"), false
	}
	return strings.ToValidUTF8(string(text[:limit]), ""), true
}
