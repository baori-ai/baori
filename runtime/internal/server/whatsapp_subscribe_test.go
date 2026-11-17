package server_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/server"
)

const metaSubscribeRoutes = `{"entries":1,"routes":[{"kind":"webhook","source":"whatsapp",` +
	`"address":"/webhooks/whatsapp",` +
	`"agent":"chats","file":"entries/agents.ts","auth":{"kind":"signature","connection":"whatsapp"},"public":false,` +
	`"signing":{"scheme":"hmac-sha256","connection":"whatsapp","secret":"WHATSAPP_APP_SECRET","tolerance":300,` +
	`"deliveryId":{"field":"id"},"signatureHeader":"X-Hub-Signature-256","encoding":"hex","prefix":"sha256=",` +
	`"timestamp":false,"verifyToken":"WHATSAPP_VERIFY_TOKEN"}}]}`

const metaVerifyEnv = "WHATSAPP_VERIFY_" + "TOKEN"

const metaVerifyWord = "fake-verify-word"

func TestAC21MetaSubscribeCheckGetsItsChallengeAsPlainTextAndAWrongTokenNothing(t *testing.T) {
	source := entries.NewSource("")
	table, err := entries.Parse([]byte(metaSubscribeRoutes))
	if err != nil {
		t.Fatal(err)
	}
	source.Set(table)
	s := newSiteWith(t, func(options *server.Options) {
		options.Entries = source
		options.Env = func(key string) string {
			return map[string]string{metaVerifyEnv: metaVerifyWord}[key]
		}
	})
	ask := "/webhooks/whatsapp?hub.mode=subscribe&hub.challenge=1158201444&hub.verify_token="
	got := s.fetch("GET", ask+metaVerifyWord, "", "")
	if got.status != 200 || got.body != "1158201444" || got.header.Get("X-Content-Type-Options") != "nosniff" ||
		got.header.Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("the right token: %+v", got)
	}
	for _, path := range []string{ask + "fake-wrong-word", "/webhooks/nowhere?hub.mode=subscribe"} {
		if got := s.fetch("GET", path, "", ""); got.status != 404 || got.body == "1158201444" {
			t.Errorf("%s answered %+v", path, got)
		}
	}
}

func TestAC21RepeatedWrongVerifyTokensSpendTheRouteBucketAndAreThrottled(t *testing.T) {
	limited := strings.Replace(metaSubscribeRoutes, `"public":false,`,
		`"public":false,"rateLimit":{"count":2,"per":"min"},`, 1)
	source := entries.NewSource("")
	table, err := entries.Parse([]byte(limited))
	if err != nil {
		t.Fatal(err)
	}
	source.Set(table)
	s := newSiteWith(t, func(options *server.Options) {
		options.Entries = source
		options.Env = func(key string) string {
			return map[string]string{metaVerifyEnv: metaVerifyWord}[key]
		}
	})
	ask := "/webhooks/whatsapp?hub.mode=subscribe&hub.challenge=1158201444&hub.verify_token="
	for range 2 {
		if got := s.fetch("GET", ask+"fake-wrong-word", "", ""); got.status != 404 {
			t.Fatalf("a wrong token within the bucket: %+v", got)
		}
	}
	for _, token := range []string{"fake-wrong-word", metaVerifyWord} {
		got := s.fetch("GET", ask+token, "", "")
		if got.status != 429 || got.header.Get("Retry-After") == "" || got.body == "1158201444" {
			t.Errorf("%s past the bucket answered %+v", token, got)
		}
	}
}
