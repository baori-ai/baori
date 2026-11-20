package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/store/dataapi"
)

func dataapiServing(t *testing.T, env map[string]string) serving {
	t.Helper()
	inProject(t, "storage/\n")
	if err := os.MkdirAll(".baori", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(".baori", "store.json"),
		[]byte(`{"store":1,"connection":"aurora"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return serving{
		options: serveOptions{store: "storage/baori.db", storeConfig: ".baori/store.json"},
		logger:  slog.New(slog.DiscardHandler), clock: fixedClock{},
		env: func(key string) string { return env[key] },
	}
}

func dataapiTable(settings map[string]any) *connections.Table {
	return &connections.Table{Connections: map[string]connections.Connection{
		"aurora": {Driver: dataapi.Name, Settings: settings},
	}}
}

const sampleRegion = "eu-west-1"

// Proves AC-6.
func TestAC6ADataapiStoreConnectionMissingItsSettingsIsRefusedByConnection(t *testing.T) {
	s := dataapiServing(t, nil)
	table := dataapiTable(map[string]any{"region": sampleRegion})
	_, err := openStore(context.Background(), s, table)
	if err == nil || !strings.Contains(err.Error(), "aurora") ||
		!strings.Contains(err.Error(), "resourceArn") {
		t.Fatalf("a dataapi connection missing its settings gave %v", err)
	}
}

func TestAC6ADataapiStoreTargetsTheEndpointSeamAndNamesTheConnectionOnFailure(t *testing.T) {
	s := dataapiServing(t, map[string]string{aws.EndpointKey: "http://127.0.0.1:1"})
	table := dataapiTable(map[string]any{
		"region": sampleRegion, "resourceArn": "arn:cluster", "secretArn": "arn:secret", "database": "runs",
	})
	_, err := openStore(context.Background(), s, table)
	if err == nil || !strings.Contains(err.Error(), "aurora") {
		t.Fatalf("an unreachable dataapi store gave %v", err)
	}
	if strings.Contains(err.Error(), "127.0.0.1") || strings.Contains(err.Error(), "arn:secret") {
		t.Fatalf("the error leaked the endpoint or the secret: %v", err)
	}
}
