// Package vendorwire holds the vendor-shaped parts of a live package call that need no network: the idempotency key a
// field takes, a rate limit a vendor answers as 403, and a mail tool's message written from or read into structured
// fields. The executor calls it; it never sends anything itself.
package vendorwire

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/mailtext"
)

// MaxText is the most plain text, in bytes, a read message gives; the rest is cut and the answer says truncated.
const MaxText = 100_000

// ErrMessage marks a mail tool's message the guard cannot write or read.
var ErrMessage = errors.New("the message cannot be written or read")

// KeyOf is the idempotency key a write sends: the operation id, kept to the characters the field takes.
func KeyOf(idempotency *connections.Idempotency, operation string) string {
	if idempotency == nil || idempotency.Alphabet != "base32hex" {
		return operation
	}
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'v' {
			return r
		}
		return -1
	}, strings.ToLower(operation))
}

// RateLimited says whether a 403 answer is Google's rate limit: an error whose reasons name rateLimitExceeded or
// userRateLimitExceeded.
func RateLimited(data []byte) bool {
	var answer struct {
		Error struct {
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &answer) != nil {
		return false
	}
	for _, one := range answer.Error.Errors {
		if one.Reason == "rateLimitExceeded" || one.Reason == "userRateLimitExceeded" {
			return true
		}
	}
	return false
}

// SenderOf reads the signed-in account's own address from the sender answer.
func SenderOf(data []byte, field string) (string, error) {
	var answer map[string]any
	if json.Unmarshal(data, &answer) != nil {
		return "", fmt.Errorf("%w: the sender answer cannot be read", ErrMessage)
	}
	address, _ := answer[field].(string)
	if address == "" {
		return "", fmt.Errorf("%w: the sender answer names no address", ErrMessage)
	}
	return address, nil
}

func texts(value any) []string {
	listed, _ := value.([]any)
	out := make([]string, 0, len(listed))
	for _, one := range listed {
		out = append(out, fmt.Sprint(one))
	}
	return out
}

// Composed is the JSON body of a compose tool: the message written from the bound fields to, cc, subject and body,
// from the signed-in account, base64url in the message's field. A header value with a line break is refused.
func Composed(message *connections.Message, fields map[string]any, from, operation string, now time.Time) (
	[]byte, error,
) {
	subject, _ := fields["subject"].(string)
	body, _ := fields["body"].(string)
	written, err := mailtext.Compose(mailtext.Message{
		From: from, To: texts(fields["to"]), Cc: texts(fields["cc"]), Subject: subject, Body: body, ID: operation,
		Date: now.UTC(),
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMessage, err)
	}
	return json.Marshal(map[string]string{message.Field: base64.RawURLEncoding.EncodeToString(written)})
}

// Decoded reads a read tool's answer: the base64url message in the message's field becomes its headers, its plain
// text and whether the text was cut, beside the answer's id and threadId.
func Decoded(message *connections.Message, output any) (any, error) {
	answer, _ := output.(map[string]any)
	raw, _ := answer[message.Field].(string)
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(raw, "="))
	if err != nil || raw == "" {
		return nil, fmt.Errorf("%w: the answer holds no message in %s", ErrMessage, message.Field)
	}
	read, err := mailtext.ReadMessage(data, MaxText)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMessage, err)
	}
	headers := map[string]any{}
	for name, value := range read.Headers {
		headers[name] = value
	}
	decoded := map[string]any{"headers": headers, "text": read.Text, "truncated": read.Truncated}
	for _, name := range []string{"id", "threadId"} {
		if value, ok := answer[name]; ok {
			decoded[name] = value
		}
	}
	return decoded, nil
}
