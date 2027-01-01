package framewire

import (
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels/mailed"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/mail"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/outbox"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
)

// mailDriver is the driver of a mail connection, and sendMail its tool that sends one message.
const (
	mailDriver = "email"
	sendMail   = "send-mail"
)

// Letters is what approval emails are made of: the connections and their tools, what calls them, the people of the
// approvers file, and the runtime's own address the confirm links open on.
type Letters struct {
	Connector   engine.Connector
	Connections *connections.Table
	Tools       *connections.Tools
	People      mailed.People
	Env         func(string) string
	Now         func() time.Time
	Runtime     string
	Logger      *slog.Logger
}

// ApprovalMail puts the mail connections beside the card channels, so an approval whose via names one is emailed to
// its approvers. It gives the cards alone on fakes, without BAORI_MAIL_LINK_KEY, and when no connection sends mail; a
// broken key does too, since Build reads it again and stops the guard with its sentence.
func ApprovalMail(cards seams.Channels, l Letters) seams.Channels {
	live, isLive := l.Connector.(*connector.Live)
	if !isLive || live.Mail == nil || l.Connections == nil {
		return cards
	}
	links, err := linksOf(l.Env)
	if links == nil || err != nil {
		return cards
	}
	senders := map[string]outbox.Sender{}
	for name, connection := range l.Connections.Connections {
		if tool, found := l.Tools.Find(name + "/" + sendMail); found && connection.Driver == mailDriver {
			senders[name] = mail.Approvals{Executor: live.Mail, Tool: tool}
		}
	}
	if len(senders) == 0 {
		return cards
	}
	return mailed.New(mailed.Options{
		Cards: cards, Senders: senders, People: l.People, Logger: l.Logger,
		Mailer: outbox.Mailer{Links: links, Now: l.Now, Runtime: l.Runtime, Environment: l.Env(PeersEnvironment)},
	})
}
