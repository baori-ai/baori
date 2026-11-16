package connector_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/mcp"
)

const (
	intercomHost  = "mcp.intercom.com"
	intercomName  = "intercom"
	intercomKey   = "INTERCOM_ACCESS_TOKEN"
	intercomToken = "planted-intercom-token-2b7c"
	intercomAddr  = "203.0.113.40"
	plainOutput   = `{"type":"object","required":["text"],"properties":{"text":{"type":"string"}}}`
)

type intercomCall struct {
	Tool   string         `json:"tool"`
	Input  map[string]any `json:"input"`
	Answer map[string]any `json:"answer"`
}

func intercomRecorded(t *testing.T) ([]intercomCall, map[string]string) {
	t.Helper()
	var answers struct {
		Calls []intercomCall `json:"calls"`
	}
	var pin struct {
		Tools []struct {
			Name string `json:"name"`
			Tool string `json:"tool"`
		} `json:"tools"`
	}
	for file, into := range map[string]any{"answers.json": &answers, "pinned.json": &pin} {
		data, err := fs.ReadFile(os.DirFS("../../../packages/connector-intercom"), file)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, into); err != nil {
			t.Fatal(err)
		}
	}
	names := map[string]string{}
	for _, tool := range pin.Tools {
		names[tool.Tool] = tool.Name
	}
	return answers.Calls, names
}

func intercomCallers(t *testing.T, url string) (*connector.Callers, *vendortest.Server) {
	t.Helper()
	s := vendortest.New(intercomHost, "mcp.eu.intercom.com")
	t.Cleanup(s.Close)
	table := &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		intercomName: {
			Driver: connections.DriverMCP, Settings: map[string]any{"url": url}, Hosts: []string{intercomHost},
			Env:    []connections.EnvKey{{Setting: keySetting, Key: intercomKey}},
			SignIn: &connections.SignIn{Kind: connections.SignInKey},
		},
	}}
	resolver := vendortest.NewResolver().Answer(intercomHost, intercomAddr).Answer("mcp.eu.intercom.com", intercomAddr)
	return connector.NewCallers(connector.Source{
		Table: table, Env: func(key string) string { return map[string]string{intercomKey: intercomToken}[key] },
		Fence: connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()},
	}), s
}

func rpc(id, result string) vendortest.Answer {
	return vendortest.Answer{Status: http.StatusOK, Body: `{"jsonrpc":"2.0","id":` + id + `,"result":` + result + `}`}
}

func session(result string) []vendortest.Answer {
	return []vendortest.Answer{
		rpc("1", `{"protocolVersion":"`+mcp.ProtocolVersion+`"}`), {Status: http.StatusAccepted}, rpc("2", result),
	}
}

func textResult(t *testing.T, text string) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{"content": []map[string]string{{"type": textField, textField: text}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func intercomTool(name string) connections.Tool {
	return connections.Tool{Connection: intercomName, Name: name, Output: json.RawMessage(plainOutput)}
}

func TestAC44AC19EveryIntercomToolAnswersFromTheRecordedFixtureWithTheTokenOnlyOnItsHost(t *testing.T) {
	calls, names := intercomRecorded(t)
	callers, s := intercomCallers(t, "https://"+intercomHost+"/mcp")
	var script []vendortest.Answer
	for _, call := range calls {
		text, _ := call.Answer[textField].(string)
		script = append(script, session(textResult(t, text))...)
	}
	s.Script(script...)
	for _, call := range calls {
		text, _ := call.Answer[textField].(string)
		output, err := callers.Call(context.Background(), intercomTool(names[call.Tool]), call.Input)
		if err != nil || !reflect.DeepEqual(output, map[string]any{textField: text}) {
			t.Fatalf("%s: got %v %v", call.Tool, output, err)
		}
		if said, _ := json.Marshal(output); strings.Contains(string(said), intercomToken) {
			t.Fatalf("%s: the token reached the answer", call.Tool)
		}
	}
	onlyOnIntercom(t, s)
}

func onlyOnIntercom(t *testing.T, s *vendortest.Server) {
	t.Helper()
	for _, seen := range s.Seen() {
		if seen.Host != intercomHost || seen.Header.Get("Authorization") != "Bearer "+intercomToken {
			t.Fatalf("a request reached %s with %q", seen.Host, seen.Header.Get("Authorization"))
		}
	}
	for _, dialed := range s.Dialed() {
		if dialed != intercomAddr+":443" {
			t.Fatalf("dialled %s", dialed)
		}
	}
}

func TestAC25AnIntercomErrorThatEchoesTheTokenCarriesNoToken(t *testing.T) {
	callers, s := intercomCallers(t, "https://"+intercomHost+"/mcp")
	s.Script(session(`{"isError":true,"content":[{"type":"text","text":"bad token Bearer ` + intercomToken + `"}]}`)...)
	_, err := callers.Call(context.Background(), intercomTool("get_contact"), map[string]any{"id": "1"})
	if err == nil || strings.Contains(err.Error(), intercomToken) || !strings.Contains(err.Error(), "not trusted") {
		t.Fatalf("got %v, want an untrusted vendor error with no token", err)
	}
}

func TestAC19AnIntercomServerOffTheDeclaredHostIsNeverReached(t *testing.T) {
	callers, s := intercomCallers(t, "https://mcp.eu.intercom.com/mcp")
	s.Script(session(textResult(t, "{}"))...)
	_, err := callers.Call(context.Background(), intercomTool("get_contact"), map[string]any{"id": "1"})
	if err == nil || len(s.Seen()) != 0 || strings.Contains(err.Error(), intercomToken) {
		t.Fatalf("got %v and %d requests, want a refusal before any request", err, len(s.Seen()))
	}
}
