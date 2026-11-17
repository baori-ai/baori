package server_test

import (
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
			return map[string]string{metaVerifyEnv: "fake-verify-word"}[key]
		}
	})
	ask := "/webhooks/whatsapp?hub.mode=subscribe&hub.challenge=1158201444&hub.verify_token="
	got := s.fetch("GET", ask+"fake-verify-word", "", "")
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
