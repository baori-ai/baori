package models_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models"
)

const euro = "EUR"

const example = "../../../packages/contract/examples/models/models.json"

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestTheEmbeddedSchemaIsAByteCopyOfTheContract(t *testing.T) {
	if !bytes.Equal(read(t, "../../../packages/contract/schema/models.json"), read(t, "models.schema.json")) {
		t.Fatal("models.schema.json differs from the contract, run go generate ./internal/models")
	}
}

func TestTheExampleLoadsWithEachNameInFallbackOrder(t *testing.T) {
	table, err := models.Load(example)
	if err != nil {
		t.Fatal(err)
	}
	strong := table.Entries("strong")
	if len(strong) != 2 || strong[0].ID() != "anthropic:claude-sonnet-4-5" || strong[1].Model != "claude-haiku-4-5" {
		t.Fatalf("strong lists %+v", strong)
	}
	if table.Entries("unknown") != nil || table.Prompt("classify-ticket") == "" || table.Prompt("other") != "" {
		t.Fatal("an unknown name or prompt must give nothing")
	}
	var none *models.Table
	if none.Entries("cheap") != nil || none.Prompt("x") != "" {
		t.Fatal("no table answers nothing")
	}
}

func TestAFileOfAnotherFormatALatestAliasOrAnUnknownFieldIsRefused(t *testing.T) {
	text := string(read(t, example))
	cases := map[string]string{
		"format":     strings.Replace(text, `"format": 1`, `"format": 2`, 1),
		"latest":     strings.Replace(text, `"claude-sonnet-4-5"`, `"claude-sonnet-latest"`, 1),
		"unknown":    strings.Replace(text, `"format": 1,`, `"format": 1, "key": "x",`, 1),
		"AC-15 host": strings.Replace(text, `"maxTokens": 1024,`, `"maxTokens": 1024, "baseUrl": "https://x.example",`, 1),
		"json":       "{",
		"shape":      `{"format":1,"models":[],"prompts":{}}`,
	}
	for name, body := range cases {
		if _, err := models.Parse([]byte(body)); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
	if _, err := models.Load(filepath.Join(t.TempDir(), "missing.json")); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("a missing file must be refused, got %v", err)
	}
	bad := filepath.Join(t.TempDir(), "models.json")
	if err := os.WriteFile(bad, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := models.Load(bad); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("a broken file must be refused, got %v", err)
	}
}

func TestACostIsTheTokensAtTheEntrysPrice(t *testing.T) {
	entry := models.Entry{Driver: "anthropic", Model: "m", Price: models.Price{In: 1, Out: 5, Currency: euro}}
	cost := entry.Cost(1000, 200)
	if cost.Money.Amount != 0.002 || cost.Money.Currency != euro || cost.TokensIn != 1000 || cost.TokensOut != 200 {
		t.Fatalf("cost %+v %+v", cost, cost.Money)
	}
	most := models.MostTokensIn(models.Request{Prompt: "abc", Input: map[string]any{"a": 1}, Schema: []byte("{}")})
	if most != models.ToolOverhead+3+7+2 {
		t.Fatalf("most tokens in %d", most)
	}
	if models.MostTokensIn(models.Request{Input: func() {}}) != models.ToolOverhead {
		t.Fatal("an input that does not encode counts only the tool call's overhead")
	}
}

func TestAC4TheWorstCaseIsTheMostTokensInAndTheMaxTokensOutAtThePrice(t *testing.T) {
	entry := models.Entry{Driver: "anthropic", Model: "m", Price: models.Price{In: 1, Out: 5, Currency: euro}}
	req := models.Request{Prompt: "abc", Input: map[string]any{"a": 1}, Schema: []byte("{}"), MaxTokens: 200}
	most := entry.MostCost(req)
	if most.TokensIn != models.MostTokensIn(req) || most.TokensOut != 200 ||
		most.Money.Amount != entry.Cost(models.MostTokensIn(req), 200).Money.Amount {
		t.Fatalf("most cost %+v", most)
	}
}
