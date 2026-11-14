package connections_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

const toolsExample = "../../../packages/contract/examples/connectors/tools.json"

func TestTheEmbeddedToolsSchemaIsAByteCopyOfTheContract(t *testing.T) {
	contract := read(t, "../../../packages/contract/schema/tools.json")
	if !bytes.Equal(contract, read(t, "tools.schema.json")) {
		t.Fatal("tools.schema.json differs from the contract, run go generate ./internal/connections")
	}
}

func TestTheToolsExampleParsesWithEachToolsSourceAccessAndServerName(t *testing.T) {
	table, err := connections.LoadTools(toolsExample)
	if err != nil {
		t.Fatalf("loading the example: %v", err)
	}
	want := map[string][4]string{
		"tracker/create-issue":       {connections.SourceMCP, "write", "create_issue", ""},
		"desk/get-ticket":            {connections.SourceOpenAPI, "read", "", "GET"},
		"payments/retrieve-customer": {connections.SourcePackage, "read", "", "GET"},
	}
	for name, expected := range want {
		found, _ := table.Find(name)
		if got := [4]string{found.Source, found.Access, found.Name, found.Method}; got != expected {
			t.Errorf("%s must decode as %v, got %+v", name, expected, found)
		}
	}
	if _, ok := table.Find("tracker/ghost"); ok {
		t.Error("a tool the table does not hold must not be found")
	}
}

func TestAMissingToolsFileAnEmptyPathAndNoTableHoldNoTool(t *testing.T) {
	for _, path := range []string{"", filepath.Join(t.TempDir(), "tools.json")} {
		table, err := connections.LoadTools(path)
		if err != nil || table.Format != connections.ToolsFormat || len(table.Tools) != 0 {
			t.Errorf("path %q must be the empty table, got %+v and %v", path, table, err)
		}
	}
	var none *connections.Tools
	if _, ok := none.Find("tracker/create-issue"); ok {
		t.Error("no table holds no tool")
	}
}

func TestABrokenToolsFileIsRefusedWithASentence(t *testing.T) {
	cases := map[string]string{
		"not JSON":       `{`,
		"no format":      `{"tools":{}}`,
		"format 2":       `{"format":2,"tools":{}}`,
		"an unknown key": `{"format":1,"tools":{},"keys":{}}`,
		"a bad name":     `{"format":1,"tools":{"Tracker":{}}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := connections.ParseTools([]byte(body)); !errors.Is(err, connections.ErrToolsInvalid) {
				t.Errorf("the file must be refused, got %v", err)
			}
		})
	}
	_, err := connections.ParseTools([]byte(`{"format":2,"tools":{}}`))
	want := "it is format 2 and this guard reads format 1, so build with the baori that matches this guard"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("an unknown format must be refused with %q, got %v", want, err)
	}
}

func TestAToolsFileThatCannotBeReadIsNamedWithItsPath(t *testing.T) {
	folder := t.TempDir()
	if _, err := connections.LoadTools(folder); !errors.Is(err, connections.ErrToolsInvalid) {
		t.Errorf("a folder is not a tools file, got %v", err)
	}
	file := filepath.Join(folder, "tools.json")
	if err := os.WriteFile(file, []byte(`{"format":1}`), 0o600); err != nil {
		t.Fatalf("writing: %v", err)
	}
	_, err := connections.LoadTools(file)
	if !errors.Is(err, connections.ErrToolsInvalid) || !strings.Contains(err.Error(), file) {
		t.Errorf("a broken file must be named, got %v", err)
	}
}

func TestAToolRequestBlockAndAConnectionLivePolicyDecode(t *testing.T) {
	tools, err := connections.ParseTools([]byte(`{"format":1,"tools":{"pay/create-refund":{"connection":"pay",
		"source":"package","access":"write","description":"d","input":{"type":"object"},"output":{"type":"object"},
		"hash":"sha256:` + strings.Repeat("a", 64) + `","method":"POST","path":"/v1/refunds","request":{
		"in":{"id":"path"},"body":"flat","encoding":"form","idempotency":{"header":"Idempotency-Key"},
		"failed":{"field":"ok","equals":false,"reason":"error"}}}}}`))
	if err != nil {
		t.Fatalf("the request block must parse: %v", err)
	}
	request := tools.Tools["pay/create-refund"].Request
	if request.In["id"] != connections.InPath || request.Encoding != connections.EncodingForm ||
		request.Idempotency.Header != "Idempotency-Key" || request.Failed.Equals != false {
		t.Errorf("the request block must decode, got %+v", request)
	}
	table, err := connections.Parse([]byte(`{"format":1,"connections":{"pay":{"driver":"stripe","settings":{},
		"env":[],"server":"https://api.stripe.com","live":{"timeout":"45s","retries":1,"ports":[443]}}}}`))
	if err != nil {
		t.Fatalf("the live policy must parse: %v", err)
	}
	if got := table.Connections["pay"]; got.Server != "https://api.stripe.com" || *got.Live.Retries != 1 {
		t.Errorf("the server and the live policy must decode, got %+v", got)
	}
}
