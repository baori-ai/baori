package connections_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

const example = "../../../packages/contract/examples/connections/connections.json"

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return data
}

func TestTheEmbeddedSchemaIsAByteCopyOfTheContract(t *testing.T) {
	contract := read(t, "../../../packages/contract/schema/connections.json")
	if !bytes.Equal(contract, read(t, "connections.schema.json")) {
		t.Fatal("connections.schema.json differs from the contract, run go generate ./internal/connections")
	}
}

func TestTheExampleParsesAndEachConnectionReachesOnlyItsOwnHosts(t *testing.T) {
	table, err := connections.Load(example)
	if err != nil {
		t.Fatalf("loading the example: %v", err)
	}
	if table.Driver("carrier") != connections.DriverHTTP || table.Driver("shop") != "fakes" {
		t.Fatalf("the example must decode with its drivers, got %+v", table)
	}
	if !slices.Equal(table.Hosts("carrier"), []string{"api.carrier.example"}) || len(table.Hosts("shop")) != 0 {
		t.Errorf("hosts must come per connection, got %v and %v", table.Hosts("carrier"), table.Hosts("shop"))
	}
	if !table.Allows("carrier", "api.carrier.example") || table.Allows("shop", "api.carrier.example") {
		t.Error("a host is allowed on its own connection only")
	}
}

func TestAnUnknownConnectionReachesNothing(t *testing.T) {
	table, err := connections.Load(example)
	if err != nil {
		t.Fatalf("loading the example: %v", err)
	}
	if !table.Known("carrier") || table.Known("ghost") || table.Allows("ghost", "api.carrier.example") {
		t.Error("an unknown connection reaches nothing")
	}
}

func TestAc24AnUnknownFormatIsRefusedWithAStatedSentence(t *testing.T) {
	data := bytes.Replace(read(t, example), []byte(`"format": 1`), []byte(`"format": 2`), 1)
	_, err := connections.Parse(data)
	want := "it is format 2 and this guard reads format 1, so build with the baori that matches this guard"
	if !errors.Is(err, connections.ErrInvalid) || err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("an unknown format must be refused with a sentence, got %v", err)
	}
}

func TestABrokenFileIsRefusedAndAnEmptyPathReachesNothing(t *testing.T) {
	cases := map[string]string{
		"not JSON":       `{`,
		"no format":      `{"connections":{}}`,
		"an unknown key": `{"format":1,"connections":{},"secrets":{}}`,
		"a value on keys": `{"format":1,"connections":{"a":{"driver":"http","settings":{},` +
			`"env":[{"setting":"t","key":"K","fallback":false,"value":"v"}]}}}`,
		"a bad host list": `{"format":1,"connections":{"a":{"driver":"http","settings":{},"env":[],"hosts":"x"}}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := connections.Parse([]byte(body)); !errors.Is(err, connections.ErrInvalid) {
				t.Errorf("the file must be refused, got %v", err)
			}
		})
	}
	if _, err := connections.Load(filepath.Join(t.TempDir(), "missing.json")); !errors.Is(err, connections.ErrInvalid) {
		t.Errorf("a missing file must be refused, got %v", err)
	}
	empty, err := connections.Load("")
	if err != nil || empty.Known("shop") || empty.Allows("shop", "a.example") {
		t.Errorf("an empty path must be the empty table, got %+v and %v", empty, err)
	}
}

func TestAc64TheGoSignInAgreesWithTheContractOnRevokeQueryExpiryAndEndUser(t *testing.T) {
	body := `{"format":1,"connections":{"cal":{"driver":"cal","settings":{},"env":[],"endUser":true,` +
		`"signIn":{"kind":"person","authorize":"https://a.example/auth","token":"https://a.example/token",` +
		`"scopes":["read"],"revoke":"https://a.example/revoke","query":"access_token","expires":1800}}}}`
	table, err := connections.Parse([]byte(body))
	if err != nil {
		t.Fatalf("an end-user person connection must parse, got %v", err)
	}
	cal := table.Connections["cal"]
	in := cal.SignIn
	if !cal.EndUser || in.Revoke != "https://a.example/revoke" || in.Query != "access_token" || in.Expires != 1800 {
		t.Fatalf("the sign-in must carry every declared field, got %+v", cal)
	}
	keyed := strings.Replace(body, `"kind":"person"`, `"kind":"key"`, 1)
	if _, err := connections.Parse([]byte(keyed)); !errors.Is(err, connections.ErrInvalid) {
		t.Fatalf("an end-user mark without a person sign-in must be refused, got %v", err)
	}
}

func TestAC64ThePersonSignInExampleLoadsWithItsRevokeAndEndUserMark(t *testing.T) {
	table, err := connections.Load("../../../packages/contract/examples/connections/connections-person.json")
	if err != nil {
		t.Fatalf("loading the person example: %v", err)
	}
	calendar, drive := table.Connections["calendar"], table.Connections["drive"]
	if !calendar.EndUser || drive.EndUser || calendar.SignIn.Kind != connections.SignInPerson ||
		drive.SignIn.Revoke == "" || calendar.SignIn.Expires != 3600 {
		t.Fatalf("the person example decoded as %+v and %+v", calendar, drive)
	}
}
