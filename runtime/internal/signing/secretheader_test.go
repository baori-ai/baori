package signing_test

import (
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	telegramHeader = "X-Telegram-Bot-Api-Secret-Token"
	telegramSecret = "fixture_telegram-secret-token-planted-41"
)

func telegramDelivery(values ...string) signing.Request {
	header := http.Header{}
	for _, value := range values {
		header.Add(telegramHeader, value)
	}
	return signing.Request{
		Scheme: signing.SchemeSecretHeader, Secret: telegramSecret, Header: header,
		Body: []byte(`{"update_id":10000}`), Headers: signing.Headers{Signature: telegramHeader},
	}
}

func TestAC20ASecretHeaderDeliveryVerifiesOnlyWithTheSameSecret(t *testing.T) {
	if err := signing.Verify(telegramDelivery(telegramSecret)); err != nil {
		t.Fatalf("the right secret token was refused: %v", err)
	}
	for name, r := range map[string]signing.Request{
		"wrong":     telegramDelivery("fixture_telegram-secret-token-planted-42"),
		"longer":    telegramDelivery(telegramSecret + "x"),
		"shorter":   telegramDelivery(telegramSecret[:10]),
		"missing":   telegramDelivery(),
		"empty":     telegramDelivery(""),
		"twice":     telegramDelivery(telegramSecret, telegramSecret),
		"no secret": func() signing.Request { r := telegramDelivery(telegramSecret); r.Secret = ""; return r }(),
		"no header": func() signing.Request {
			r := telegramDelivery(telegramSecret)
			r.Headers.Signature = ""
			return r
		}(),
	} {
		if err := signing.Verify(r); err == nil {
			t.Errorf("the %s delivery was let in", name)
		}
	}
}

func TestAC20ASecretHeaderDeliveryIsReadFromItsNamedHeaderInAnyCase(t *testing.T) {
	r := telegramDelivery()
	r.Header.Set("x-telegram-bot-api-secret-token", telegramSecret)
	if err := signing.Verify(r); err != nil {
		t.Fatalf("a lower case header was refused: %v", err)
	}
	r.Header = http.Header{"Authorization": {telegramSecret}}
	if err := signing.Verify(r); err == nil {
		t.Fatal("the secret in another header was let in")
	}
}
