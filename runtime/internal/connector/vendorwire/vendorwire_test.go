package vendorwire

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

const rawField = "raw"

func TestAC8TheEventIdKeepsOnlyLowercaseAToVAndDigitsOfTheOperationId(t *testing.T) {
	base32 := &connections.Idempotency{Field: "id", Alphabet: "base32hex"}
	if got := KeyOf(base32, "op_0A1b2Cz9"); got != "op0a1b2c9" {
		t.Fatalf("the key was %q", got)
	}
	if got := KeyOf(&connections.Idempotency{Field: "id"}, "op_1"); got != "op_1" {
		t.Fatalf("a field with no alphabet changed the key to %q", got)
	}
	if got := KeyOf(nil, "op_1"); got != "op_1" {
		t.Fatalf("no idempotency changed the key to %q", got)
	}
}

func TestAC11OnlyGooglesRateLimitReasonsMakeA403ALimit(t *testing.T) {
	for body, want := range map[string]bool{
		`{"error":{"errors":[{"reason":"rateLimitExceeded"}]}}`:       true,
		`{"error":{"errors":[{"reason":"userRateLimitExceeded"}]}}`:   true,
		`{"error":{"errors":[{"reason":"insufficientPermissions"}]}}`: false,
		`not json`: false,
	} {
		if RateLimited([]byte(body)) != want {
			t.Errorf("%s was not read as %v", body, want)
		}
	}
}

func TestAC7TheSenderAnswerGivesTheAccountsOwnAddress(t *testing.T) {
	if got, err := SenderOf([]byte(`{"emailAddress":"ann@example.com"}`), "emailAddress"); err != nil ||
		got != "ann@example.com" {
		t.Fatalf("the sender was %q %v", got, err)
	}
	for _, body := range []string{`{}`, `nope`} {
		if _, err := SenderOf([]byte(body), "emailAddress"); !errors.Is(err, ErrMessage) {
			t.Errorf("%s gave %v", body, err)
		}
	}
}

func TestAC7ComposedSendsTheMessageBase64urlInItsFieldAndRefusesALineBreak(t *testing.T) {
	message := &connections.Message{Kind: connections.MessageCompose, Field: rawField}
	fields := map[string]any{"to": []any{"robin@example.com"}, "subject": "Hi", "body": "Hello"}
	now := time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC)
	body, err := Composed(message, fields, "ann@example.com", "op_1", now)
	if err != nil {
		t.Fatal(err)
	}
	var sent map[string]string
	_ = json.Unmarshal(body, &sent)
	text, err := base64.RawURLEncoding.DecodeString(sent[rawField])
	if err != nil || !strings.Contains(string(text), "From: ann@example.com\r\n") {
		t.Fatalf("the raw message was %q %v", text, err)
	}
	fields["subject"] = "Hi\r\nBcc: x@example.com"
	if _, err := Composed(message, fields, "ann@example.com", "op_1", now); !errors.Is(err, ErrMessage) {
		t.Fatalf("a line break was sent: %v", err)
	}
}

func TestAC4DecodedGivesHeadersTextAndTheIdsOfTheAnswer(t *testing.T) {
	message := &connections.Message{Kind: connections.MessageRead, Field: rawField}
	raw := base64.URLEncoding.EncodeToString([]byte("Subject: Plan\r\n\r\nHello"))
	got, err := Decoded(message, map[string]any{"id": "m1", "threadId": "t1", rawField: raw})
	decoded, _ := got.(map[string]any)
	headers, _ := decoded["headers"].(map[string]any)
	if err != nil || decoded["text"] != "Hello" || decoded["id"] != "m1" || headers["subject"] != "Plan" {
		t.Fatalf("the answer decoded as %v %v", got, err)
	}
	for _, answer := range []any{map[string]any{}, map[string]any{rawField: "***"}, map[string]any{rawField: "eA"}} {
		if _, err := Decoded(message, answer); !errors.Is(err, ErrMessage) {
			t.Errorf("%v gave %v", answer, err)
		}
	}
}
