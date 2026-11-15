package connector_test

import (
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
)

const (
	mailConnName   = "mail"
	mailDriverName = "email"
)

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
	tool := connections.Tool{Connection: mailConnName, Source: connections.SourcePackage, Hash: "sha256:send"}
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
		Connection: "orders", Source: connections.SourcePackage, Hash: "sha256:find",
		Statement: &connections.Statement{SQL: "SELECT 1"},
	}
	if _, err := live.Call(context.Background(), tool, map[string]any{}); err != nil || held.ran != 1 {
		t.Fatalf("the statements seam ran the call, got %v", err)
	}
	table := &connections.Table{Connections: map[string]connections.Connection{
		"orders": {Driver: "postgres", Hosts: []string{dbAddress}, Postgres: &connections.Postgres{Host: dbAddress}},
		"store":  {Driver: "postgres"},
	}}
	tools := &connections.Tools{Tools: map[string]connections.Tool{"orders/find": tool}}
	lines := connector.Callable(table, tools)
	if len(lines) != 1 || !lines[0].Live || lines[0].Hosts[0] != dbAddress {
		t.Fatalf("doctor lists the statement live with its host, got %+v", lines)
	}
}
