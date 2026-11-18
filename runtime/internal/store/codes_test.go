package store

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// catalogRow reads a row of the run error codes table, whose cells Prettier pads with spaces to the widest one.
var catalogRow = regexp.MustCompile("(?m)^\\| `([a-z_]+)` +\\| (.+?) +\\|$")

func TestAC29EveryRunErrorCodeIsDescribedAsTheCatalogSays(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "modules", "guard", "error-catalog.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(data), "## Run error codes")
	section, _, _ = strings.Cut(section, "\n## ")
	rows := catalogRow.FindAllStringSubmatch(section, -1)
	if len(rows) != len(runCodeWords()) {
		t.Fatalf("the catalog lists %d run error codes, the guard describes %d", len(rows), len(runCodeWords()))
	}
	for _, row := range rows {
		if Describe(row[1]) != row[2] {
			t.Errorf("code %s: catalog %q, guard %q", row[1], row[2], Describe(row[1]))
		}
	}
}

func TestAC29ACodeTheCatalogDoesNotHoldSaysSo(t *testing.T) {
	if Describe("no-such-code") != NoDescription {
		t.Fatal("an unknown code must say it has no description")
	}
	if codes := SortCodes(map[string]int{"output_invalid": 2}); codes[0].Description != runCodeWords()["output_invalid"] {
		t.Fatalf("codes %+v", codes)
	}
}

func TestAC23TicketExpiredIsARunErrorCodeTheCatalogDescribes(t *testing.T) {
	if Describe("ticket_expired") == NoDescription {
		t.Fatal("ticket_expired has no run code description")
	}
	TestAC29EveryRunErrorCodeIsDescribedAsTheCatalogSays(t)
}
