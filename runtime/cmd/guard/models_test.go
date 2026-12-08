package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

const (
	sentinelKey = "sk-ant-SENTINEL-guard"
	keyName     = "ANTHROPIC_API_KEY"
	modelsText  = `{"format":1,"models":{"cheap":[{"driver":"anthropic","connection":"anthropic",` +
		`"model":"claude-haiku-4-5","maxTokens":512,"price":{"in":1,"out":5,"currency":"EUR"}}]},"prompts":{}}`
)

func modelsServing(t *testing.T, env map[string]string, flags ...string) serving {
	t.Helper()
	file := filepath.Join(t.TempDir(), "models.json")
	if err := os.WriteFile(file, []byte(modelsText), 0o600); err != nil {
		t.Fatal(err)
	}
	parsed, err := parseServe(append([]string{"--models=" + file}, flags...))
	if err != nil {
		t.Fatal(err)
	}
	return serving{options: parsed, logger: discard(), env: func(key string) string { return env[key] }}
}

func anthropicTable(driver string) *connections.Table {
	return &connections.Table{Format: 1, Connections: map[string]connections.Connection{
		"anthropic": {Driver: driver, Env: []connections.EnvKey{{Setting: keySetting, Key: keyName}}},
	}}
}

func TestAC18WithoutModelsLiveTheGuardCallsNoModel(t *testing.T) {
	s := modelsServing(t, map[string]string{keyName: sentinelKey})
	live, err := liveModels(s, anthropicTable("anthropic"))
	if err != nil || live != nil {
		t.Fatalf("a guard without --models-live must hold no models, got %v %v", live, err)
	}
}

func TestFR8TheGuardReadsTheKeyOnceAtStartFromItsOwnEnvironment(t *testing.T) {
	s := modelsServing(t, map[string]string{keyName: sentinelKey}, "--models-live")
	live, err := liveModels(s, anthropicTable("anthropic"))
	if err != nil || live == nil || live.Callers["anthropic"] == nil || len(live.Table.Entries("cheap")) != 1 {
		t.Fatalf("live models %+v, %v", live, err)
	}
}

func TestAC16AMissingKeyOrAWrongConnectionStopsTheGuardNamingIt(t *testing.T) {
	cases := map[string]struct {
		env   map[string]string
		table *connections.Table
		want  string
	}{
		"no key":       {map[string]string{}, anthropicTable("anthropic"), "needs ANTHROPIC_API_KEY"},
		"undeclared":   {map[string]string{}, &connections.Table{}, "does not declare"},
		"no table":     {map[string]string{}, nil, "does not declare"},
		"other driver": {map[string]string{keyName: sentinelKey}, anthropicTable("http"), "driver http"},
	}
	for name, c := range cases {
		_, err := liveModels(modelsServing(t, c.env, "--models-live"), c.table)
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), sentinelKey) {
			t.Errorf("%s: %v", name, err)
		}
	}
	keyless := anthropicTable("anthropic")
	keyless.Connections["anthropic"] = connections.Connection{Driver: "anthropic"}
	if _, err := liveModels(modelsServing(t, nil, "--models-live"), keyless); err == nil ||
		!strings.Contains(err.Error(), "env()") {
		t.Errorf("a connection with no key setting: %v", err)
	}
	s := modelsServing(t, nil, "--models-live")
	s.options.Models = filepath.Join(t.TempDir(), "missing.json")
	if _, err := liveModels(s, anthropicTable("anthropic")); err == nil {
		t.Error("a missing models file must stop the guard")
	}
}

func TestAC15TheGuardsTransportReadsNoProxy(t *testing.T) {
	if directTransport().Proxy != nil || osEnv("BAORI_NO_SUCH_KEY") != "" {
		t.Fatal("the model transport must not read a proxy from the environment")
	}
}

// Proves AC-10.
func TestAC10AGuardWithLiveModelsKeepsItsMonthSpendInTheSpendRecord(t *testing.T) {
	record := filepath.Join(t.TempDir(), "spend.jsonl")
	s := modelsServing(t, map[string]string{keyName: sentinelKey}, "--models-live", "--spend="+record)
	live, err := liveModels(s, anthropicTable("anthropic"))
	if err != nil {
		t.Fatal(err)
	}
	kept, err := spendOf(s, live)
	if err != nil || kept == nil {
		t.Fatalf("spend record %v, %v", kept, err)
	}
	if _, err := os.Stat(record); err != nil {
		t.Fatalf("the spend record was not created: %v", err)
	}
	if none, err := spendOf(s, nil); none != nil || err != nil {
		t.Fatal("a guard on fakes keeps a spend record")
	}
}

func TestASpendRecordThatCannotBeOpenedStopsTheGuardNamingIt(t *testing.T) {
	record := filepath.Join(t.TempDir(), "missing", "spend.jsonl")
	s := modelsServing(t, map[string]string{keyName: sentinelKey}, "--models-live", "--spend="+record)
	live, _ := liveModels(s, anthropicTable("anthropic"))
	if _, err := spendOf(s, live); err == nil || !strings.Contains(err.Error(), record) {
		t.Fatalf("the error is %v", err)
	}
}

const localURL = "LOCAL_MODEL_URL"

func tableOf(driver string, env ...connections.EnvKey) *connections.Table {
	return &connections.Table{Format: 1, Connections: map[string]connections.Connection{
		driverAnthropic: {Driver: driver, Env: env},
	}}
}

// Proves AC-28.
func TestAC28TheGuardCallsTheOpenAIAndTheLocalDriverThroughOneTable(t *testing.T) {
	cases := map[string]struct {
		table *connections.Table
		env   map[string]string
	}{
		driverOpenAI: {
			tableOf(driverOpenAI, connections.EnvKey{Setting: keySetting, Key: "OPENAI_API_KEY"}),
			map[string]string{"OPENAI_API_KEY": "sk-proj-fake-key"},
		},
		"local": {
			tableOf("local", connections.EnvKey{Setting: "url", Key: localURL}),
			map[string]string{localURL: "http://127.0.0.1:11434"},
		},
	}
	for name, c := range cases {
		live, err := liveModels(modelsServing(t, c.env, "--models-live"), c.table)
		if err != nil || live.Callers[driverAnthropic] == nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Proves AC-29.
func TestAC29ALocalConnectionOffThisMachineOrWithNoURLStopsTheGuard(t *testing.T) {
	table := tableOf("local", connections.EnvKey{Setting: "url", Key: localURL})
	far := modelsServing(t, map[string]string{localURL: "http://10.0.0.5:11434"}, "--models-live")
	if _, err := liveModels(far, table); err == nil || !strings.Contains(err.Error(), "localhost") {
		t.Fatalf("a remote local model was accepted: %v", err)
	}
	none := modelsServing(t, map[string]string{}, "--models-live")
	if _, err := liveModels(none, table); err == nil || !strings.Contains(err.Error(), localURL) {
		t.Fatalf("a local model with no url was accepted: %v", err)
	}
}
