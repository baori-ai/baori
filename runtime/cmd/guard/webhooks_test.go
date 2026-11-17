package main

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

func TestAC45TheGuardRunsTheWebhooksCommandAndRefusesItWithNoVerb(t *testing.T) {
	err := run([]string{"webhooks"})
	if err == nil || !strings.Contains(err.Error(), "register or state") {
		t.Fatalf("got %v", err)
	}
}

func TestAC43AConnectionReadingNoSettingNamesNoEnvKeyAndAGuardWithNoClockReadsItsOwn(t *testing.T) {
	if envKeyOf(connections.Connection{Env: []connections.EnvKey{{Setting: "key", Key: "K"}}}, "token") != "" {
		t.Fatal("a setting the connection does not read named an env key")
	}
	if (serving{}).clockNow()().IsZero() {
		t.Fatal("a guard with no clock set read no time")
	}
}
