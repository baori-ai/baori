package framewire_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/mail"
)

// TestAC154ApprovalEmailsNeedALiveGuardAKeyAndAMailConnection gives the cards alone when any of them lacks, so an
// approval that names the connection stays a message in the outbox as before.
func TestAC154ApprovalEmailsNeedALiveGuardAKeyAndAMailConnection(t *testing.T) {
	letters := func() framewire.Letters {
		return framewire.Letters{
			Connector: &connector.Live{Mail: &mail.Executor{}},
			Connections: &connections.Table{Connections: map[string]connections.Connection{
				"mail": {Driver: "email"}, "chat": {Driver: "slack"},
			}},
			Tools: &connections.Tools{Tools: map[string]connections.Tool{
				"mail/send-mail": {Connection: "mail", Name: "send-mail"},
				"chat/send-mail": {Connection: "chat", Name: "send-mail"},
			}},
			People: approvers.File{}, Now: time.Now, Runtime: "https://ops.shop.example", Logger: slog.New(slog.DiscardHandler),
			Env: func(key string) string {
				return map[string]string{framewire.MailLinkKey: strings.Repeat("A", 43) + "="}[key]
			},
		}
	}
	cards := channels.New(channels.Options{})
	if told := framewire.ApprovalMail(cards, letters()); !told.Holds("mail") || told.Holds("chat") {
		t.Fatal("a live guard with the key and a mail connection does not hold exactly that connection")
	}
	changes := map[string]func(*framewire.Letters){
		"fakes":              func(l *framewire.Letters) { l.Connector = nil },
		"no connections":     func(l *framewire.Letters) { l.Connections = nil },
		"no key":             func(l *framewire.Letters) { l.Env = func(string) string { return "" } },
		"a broken key":       func(l *framewire.Letters) { l.Env = func(string) string { return "?" } },
		"a short key":        func(l *framewire.Letters) { l.Env = func(string) string { return "AAAA" } },
		"no tool to send by": func(l *framewire.Letters) { l.Tools = nil },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			l := letters()
			change(&l)
			if framewire.ApprovalMail(cards, l).Holds("mail") {
				t.Error("the guard says it emails approvers")
			}
		})
	}
}
