package storewire_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/storewire"
	"github.com/baori-ai/baori/runtime/internal/secrets"
)

func TestOnAWSTheDeskAndTheSecretsAreTheEnvironmentsOwn(t *testing.T) {
	var targets []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targets = append(targets, r.Header.Get("X-Amz-Target"))
		if strings.HasPrefix(r.Header.Get("X-Amz-Target"), "secretsmanager.") {
			_, _ = w.Write([]byte(`{"SecretString":"k"}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	values := map[string]string{
		"AWS_REGION": "eu-west-1", "BAORI_DRIVERS_AWS_ENDPOINT": server.URL,
		storewire.KeyDeskTable: "baori-acme-production-desk", storewire.KeySecretsPath: "baori/env",
		storewire.KeyTarget: storewire.TargetAWS,
	}
	picked := storewire.AWSBackends(func(key string) string { return values[key] }, time.Now)
	if picked.Desk == nil || picked.Secrets == nil {
		t.Fatalf("on AWS the guard picked %+v", picked)
	}
	reader := secrets.New(time.Now, slog.New(slog.DiscardHandler), picked.Secrets)
	if value, err := reader.Get("BAORI_MEMORY_KEY"); err != nil || value != "k" {
		t.Fatalf("the memory key read %v", err)
	}
	if !strings.Contains(picked.Secrets.Where("BAORI_MEMORY_KEY"), "baori/env/BAORI_MEMORY_KEY") {
		t.Fatal("the source names another path")
	}
}

func TestOffAWSTheGuardCallsNoAWSBackend(t *testing.T) {
	none := storewire.AWSBackends(func(string) string { return "" }, time.Now)
	everyKey := storewire.AWSBackends(func(string) string { return "set" }, time.Now)
	if none.Desk != nil || none.Secrets != nil || everyKey.Desk != nil || everyKey.Secrets != nil {
		t.Fatalf("off AWS the guard picked %+v and %+v", none, everyKey)
	}
}
