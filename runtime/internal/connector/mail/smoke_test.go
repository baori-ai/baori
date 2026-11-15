package mail_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/mail"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

func TestEmailSmokeReadsOneInboxAndSendsOnlyWithWrite(t *testing.T) {
	if os.Getenv("BAORI_LIVE_SMOKE") != "1" || os.Getenv("EMAIL_SMOKE_PASSWORD") == "" {
		t.Skip("the email smoke is off: set BAORI_LIVE_SMOKE=1 and the EMAIL_SMOKE_ env")
	}
	smtpHost, imapHost := os.Getenv("EMAIL_SMOKE_SMTP_HOST"), os.Getenv("EMAIL_SMOKE_IMAP_HOST")
	declared := connections.Mail{
		SMTP: connections.Endpoint{Host: smtpHost, Port: 465, TLS: connections.TLSImplicit},
		IMAP: connections.Endpoint{Host: imapHost, Port: 993, TLS: connections.TLSImplicit},
		From: os.Getenv("EMAIL_SMOKE_FROM"),
	}
	r := newRig(t, declared, vendortest.MailScript{})
	r.table.Connections[connection] = connections.Connection{
		Driver: "email", Hosts: []string{smtpHost, imapHost}, Mail: &declared,
		Env: []connections.EnvKey{
			{Setting: "username", Key: "EMAIL_SMOKE_USERNAME"}, {Setting: "password", Key: "EMAIL_SMOKE_PASSWORD"},
		},
	}
	r.exec.Source = connector.Source{Table: r.table, Env: os.Getenv}
	r.exec = &mail.Executor{Source: r.exec.Source, Tools: r.tools}
	if _, err := r.run("search-mail", map[string]any{"limit": float64(1)}); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("EMAIL_SMOKE_WRITE") != "1" {
		return
	}
	operation := "smoke-" + time.Now().Format("20060102150405")
	ctx, cancel := context.WithTimeout(connector.WithOperation(context.Background(), operation), time.Minute)
	defer cancel()
	sent := map[string]any{"to": []any{declared.From}, subjectField: "Baori email smoke", fieldBody: "One smoke message."}
	if _, err := r.exec.Run(ctx, r.tools.Tools[connection+"/send-mail"], sent); err != nil {
		t.Fatal(err)
	}
}
