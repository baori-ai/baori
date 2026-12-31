package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
		options: serveOptions{Store: "storage/baori.db", StoreConfig: ".baori/store.json"},
		logger:  slog.New(slog.DiscardHandler), clock: fixedClock{},
		env: func(key string) string { return env[key] },
	}
}

func dataapiTable(settings map[string]any) *connections.Table {
	return &connections.Table{Connections: map[string]connections.Connection{
		"aurora": {Driver: dataapi.Name, Settings: settings},
	}}
}

const (
	sampleRegion = "eu-west-1"
	awsKeyID     = "AWS_ACCESS_KEY_ID"
	awsSecret    = "AWS_SECRET_ACCESS_KEY" //nolint:gosec // the name of a variable, no secret
)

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
	table := dataapiTable(baseSettings())
	_, err := openStore(context.Background(), s, table)
	if err == nil || !strings.Contains(err.Error(), "aurora") {
		t.Fatalf("an unreachable dataapi store gave %v", err)
	}
	if strings.Contains(err.Error(), "127.0.0.1") || strings.Contains(err.Error(), "arn:secret") {
		t.Fatalf("the error leaked the endpoint or the secret: %v", err)
	}
}

// baseSettings are the four settings every dataapi connection needs.
func baseSettings() map[string]any {
	return map[string]any{
		"region": sampleRegion, "resourceArn": "arn:cluster", "secretArn": "arn:secret", "database": "runs",
	}
}

// fullSettings are the settings a dataapi connection needs, with the resume budget given when it is not nil.
func fullSettings(budget any) map[string]any {
	settings := baseSettings()
	if budget != nil {
		settings[resumeBudgetKey] = budget
	}
	return settings
}

// @obligation AC-56 AC-59
// Covers AC-56
// Covers AC-59
func TestAC56AC59TheGuardPassesResumeBudgetSecondsThroughWithNoUpperBound(t *testing.T) {
	cases := map[any]time.Duration{nil: 0, 90.0: 90 * time.Second, 86400.0: 24 * time.Hour}
	for given, want := range cases {
		got, err := resumeBudgetOf(dataapiTable(fullSettings(given)).Connections["aurora"], "aurora")
		if err != nil || got != want {
			t.Fatalf("resumeBudgetSeconds %v gave %v %v, want %v", given, got, err, want)
		}
	}
}

// @obligation AC-57
// Covers AC-57
func TestAC57AResumeBudgetThatIsNotAPositiveWholeNumberRefusesTheGuardStart(t *testing.T) {
	for _, given := range []any{0.0, -5.0, 1.5, "60", true} {
		s := dataapiServing(t, nil)
		_, err := openStore(context.Background(), s, dataapiTable(fullSettings(given)))
		if err == nil || !strings.Contains(err.Error(), "aurora") || !strings.Contains(err.Error(), resumeBudgetKey) {
			t.Fatalf("resumeBudgetSeconds %v gave %v", given, err)
		}
	}
}
