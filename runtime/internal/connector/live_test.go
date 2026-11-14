package connector_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

func TestLiveSendsAnMCPToolToItsClientsAndEveryOtherToolToTheExecutor(t *testing.T) {
	l := newLive(t, nil)
	l.server.Script(vendortest.Answer{Body: answerA})
	both := &connector.Live{HTTP: l.executor}
	tool, _ := l.executor.Tools.Find(thingGet)
	if output, err := both.Call(context.Background(), tool, map[string]any{"id": "a"}); err != nil || output == nil {
		t.Errorf("a package tool must go to the executor, got %v %v", output, err)
	}
	if err := both.Expresses(tool); err != nil {
		t.Errorf("the executor expresses a package tool, got %v", err)
	}
	mcp := connections.Tool{Connection: "tracker", Source: connections.SourceMCP}
	if _, err := both.Call(context.Background(), mcp, nil); !isStated(err) ||
		!strings.Contains(err.Error(), "not an mcp connection") {
		t.Errorf("an mcp tool with no clients must be refused, got %v", err)
	}
	none := &connector.Live{}
	if _, err := none.Call(context.Background(), tool, nil); !isStated(err) {
		t.Errorf("a package tool with no executor must be refused, got %v", err)
	}
	if err := none.Expresses(tool); !errors.Is(err, connector.ErrNotExpressed) {
		t.Errorf("nothing expresses with no executor, got %v", err)
	}
	if err := l.executor.Expresses(mcp); !errors.Is(err, connector.ErrNotExpressed) {
		t.Errorf("the executor does not express an mcp tool, got %v", err)
	}
}

func TestAC24AToolBuiltWithoutARequestOrOnAConnectionWithNoServerKeepsItsSentence(t *testing.T) {
	l := newLive(t, nil)
	tool, _ := l.executor.Tools.Find(thingGet)
	old := tool
	old.Request = nil
	if err := l.executor.Expresses(old); !strings.Contains(err.Error(), "Run baori build again") {
		t.Errorf("a tool with no request must ask for a build, got %v", err)
	}
	connection := l.executor.Source.Table.Connections[payName]
	connection.Server = ""
	l.executor.Source.Table.Connections[payName] = connection
	if err := l.executor.Expresses(tool); !strings.Contains(err.Error(), "no https server") {
		t.Errorf("a connection with no server must be named, got %v", err)
	}
	connection.Source = &connections.Source{Server: "https://" + vendorHost}
	l.executor.Source.Table.Connections[payName] = connection
	if err := l.executor.Expresses(tool); err != nil {
		t.Errorf("a source server must do, got %v", err)
	}
}

func TestARefusedSignInARateLimitAndAFailedFieldWithNoReasonAreStated(t *testing.T) {
	l := newLive(t, &connections.Live{Retries: new(int)})
	l.server.Script(vendortest.Answer{Status: http.StatusUnauthorized}, vendortest.Answer{Status: 429},
		vendortest.Answer{Body: `{"ok":false}`}, vendortest.Answer{
			Body:   "plain words",
			Header: map[string]string{"Content-Type": "text/plain"},
		})
	if _, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"}); !errors.Is(err,
		connector.ErrSignIn) {
		t.Errorf("a 401 must name the sign-in, got %v", err)
	}
	if _, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"}); !isStated(err) ||
		!strings.Contains(err.Error(), "rate limited") {
		t.Errorf("a 429 past the retries must be stated, got %v", err)
	}
	if _, err := l.run(operation(), t, messageOut, map[string]any{textField: "hi"}); !strings.Contains(err.Error(),
		`ok is "false"`) {
		t.Errorf("a failed field with no reason must name the field, got %v", err)
	}
	if _, err := l.run(context.Background(), t, thingGet, map[string]any{"id": "a"}); err == nil ||
		!strings.Contains(err.Error(), "output schema") {
		t.Errorf("a text answer must fail an object schema, got %v", err)
	}
	if _, err := l.run(context.Background(), t, thingGet, map[string]any{"id": 5}); !isStated(err) {
		t.Errorf("an input the schema refuses must be stated, got %v", err)
	}
}

func TestAC39TheGuardSaysWhichToolsALiveRunCallsAndWhyTheOthersRefuse(t *testing.T) {
	l := newLive(t, nil)
	tools := &connections.Tools{Format: connections.ToolsFormat, Tools: map[string]connections.Tool{}}
	for name, tool := range l.executor.Tools.Tools {
		tools.Tools[name] = tool
	}
	held, _ := tools.Find(thingGet)
	header := held
	header.Request = &connections.Request{Refused: "its parameter X-Trace is a header, which the guard does not send live"}
	tools.Tools[payName+"/traced"] = header
	tools.Tools["tracker/search"] = connections.Tool{Connection: "tracker", Source: connections.SourceMCP}
	found := connector.Callable(l.executor.Source.Table, tools)
	byName := map[string]connector.Callability{}
	for _, line := range found {
		byName[line.Tool] = line
	}
	if _, listed := byName["tracker/search"]; listed {
		t.Errorf("an mcp tool is not the executor's to answer, got %v", found)
	}
	if line := byName[thingGet]; !line.Live || len(line.Hosts) == 0 || line.Refused != "" {
		t.Errorf("an expressed tool must be live with its hosts, got %+v", line)
	}
	if line := byName[payName+"/traced"]; line.Live || !strings.Contains(line.Refused, "X-Trace is a header") {
		t.Errorf("a header tool must keep its sentence, got %+v", line)
	}
	if empty := connector.Callable(nil, tools); empty[0].Live {
		t.Errorf("with no connections nothing is live, got %+v", empty)
	}
}
