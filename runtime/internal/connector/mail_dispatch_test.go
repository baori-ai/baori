package connector_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
)

const (
	mailConnName   = "mail"
	mailDriverName = "email"
)

const ordersConn = "orders"

func anyObject() json.RawMessage { return json.RawMessage(`{"type":"object"}`) }

type mailer struct{ ran int }

func (m *mailer) Handles(tool connections.Tool) bool { return tool.Connection == mailConnName }

func (m *mailer) Expresses(connections.Tool) error { return errors.New("mail refusal") }

func (m *mailer) Run(context.Context, connections.Tool, any) (any, error) {
	m.ran++
	return map[string]any{"sent": true}, nil
}

func TestAMailConnectionsToolIsCalledByTheMailExecutorAndListedLiveWithItsHosts(t *testing.T) {
	held := &mailer{}
	live := &connector.Live{Mail: held}
	tool := connections.Tool{
		Connection: mailConnName, Source: connections.SourcePackage, Hash: "sha256:send", Output: anyObject(),
	}
	if _, err := live.Call(context.Background(), tool, map[string]any{}); err != nil || held.ran != 1 {
		t.Fatalf("the mail executor ran the call, got %v", err)
	}
	if err := live.Expresses(tool); err == nil || err.Error() != "mail refusal" {
		t.Fatalf("the mail executor answers whether it expresses the tool, got %v", err)
	}
	table := &connections.Table{Connections: map[string]connections.Connection{
		"mail": {Driver: mailDriverName, Hosts: []string{"mail.example.com"}, Mail: &connections.Mail{}},
	}}
	tools := &connections.Tools{Tools: map[string]connections.Tool{"mail/send-mail": tool}}
	lines := connector.Callable(table, tools)
	if len(lines) != 1 || !lines[0].Live || lines[0].Hosts[0] != "mail.example.com" {
		t.Fatalf("doctor lists the mail tool live with its hosts, got %+v", lines)
	}
}

const dbAddress = "10.0.0.5"

type statementSeam struct{ mailer }

func (s *statementSeam) Handles(tool connections.Tool) bool { return tool.Statement != nil }

func TestAC49AStatementOfAPostgresConnectionIsCalledByTheStatementsSeamAndListedLive(t *testing.T) {
	held := &statementSeam{}
	live := &connector.Live{Mail: &mailer{}, Statements: held}
	tool := connections.Tool{
		Connection: ordersConn, Source: connections.SourcePackage, Hash: "sha256:find",
		Statement: &connections.Statement{SQL: "SELECT 1"}, Output: anyObject(),
	}
	if _, err := live.Call(context.Background(), tool, map[string]any{}); err != nil || held.ran != 1 {
		t.Fatalf("the statements seam ran the call, got %v", err)
	}
	table := &connections.Table{Connections: map[string]connections.Connection{
		ordersConn: {Driver: "postgres", Hosts: []string{dbAddress}, Postgres: &connections.Postgres{Host: dbAddress}},
		"store":    {Driver: "postgres"},
	}}
	tools := &connections.Tools{Tools: map[string]connections.Tool{"orders/find": tool}}
	lines := connector.Callable(table, tools)
	if len(lines) != 1 || !lines[0].Live || lines[0].Hosts[0] != dbAddress {
		t.Fatalf("doctor lists the statement live with its host, got %+v", lines)
	}
}

func TestAC32AMailOrStatementAnswerThatDoesNotMatchItsDeclaredOutputIsRefusedAsUnknown(t *testing.T) {
	declared := json.RawMessage(`{"type":"object","required":["id","sentAt"]}`)
	tools := []connections.Tool{
		{Connection: mailConnName, Source: connections.SourcePackage, Hash: "sha256:send", Output: declared},
		{
			Connection: ordersConn, Source: connections.SourcePackage, Hash: "sha256:find", Output: declared,
			Statement: &connections.Statement{SQL: "SELECT 1"},
		},
	}
	live := &connector.Live{Mail: &mailer{}, Statements: &statementSeam{}}
	for _, tool := range tools {
		output, err := live.Call(context.Background(), tool, map[string]any{})
		var failure *connector.Failure
		if !errors.Is(err, connector.ErrAnswer) || errors.As(err, &failure) || output != nil {
			t.Fatalf("connection %s: a non-conforming answer is refused with an unknown outcome, got %v and %v",
				tool.Connection, output, err)
		}
	}
}

func TestAC39AStatementOfAMySQLConnectionIsCalledByTheMySQLSeamAndListedLive(t *testing.T) {
	held := &statementSeam{}
	live := &connector.Live{Mail: &mailer{}, MySQL: held}
	tool := connections.Tool{
		Connection: "sales", Source: connections.SourcePackage, Hash: "sha256:sales",
		Statement: &connections.Statement{Dialect: "mysql", SQL: "SELECT 2"}, Output: anyObject(),
	}
	if _, err := live.Call(context.Background(), tool, map[string]any{}); err != nil || held.ran != 1 {
		t.Fatalf("the mysql seam ran the call, got %v", err)
	}
	table := &connections.Table{Connections: map[string]connections.Connection{
		"sales": {Driver: "mysql", Hosts: []string{dbAddress}, MySQL: &connections.MySQL{Host: dbAddress, Port: 3306}},
	}}
	lines := connector.Callable(table, &connections.Tools{Tools: map[string]connections.Tool{"sales/find": tool}})
	if len(lines) != 1 || !lines[0].Live || lines[0].Hosts[0] != dbAddress {
		t.Fatalf("doctor lists the mysql statement live with its host, got %+v", lines)
	}
}
