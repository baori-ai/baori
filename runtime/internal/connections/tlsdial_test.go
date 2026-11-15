package connections_test

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

const (
	mailHost     = "mail.example.com"
	mailConn     = "mail"
	mailLoopback = "127.0.0.1"
)

func mailTable() *connections.Table {
	return &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		mailConn: {Driver: "email", Hosts: []string{mailHost}, Mail: &connections.Mail{
			SMTP: connections.Endpoint{Host: mailHost, Port: 465, TLS: connections.TLSImplicit},
			IMAP: connections.Endpoint{Host: mailHost, Port: 993, TLS: connections.TLSImplicit},
			From: "sales@example.com",
		}},
		"crm": {Driver: "hubspot", Hosts: []string{mailHost}},
	}}
}

func mailFence(fixture *vendortest.Mail, resolver *vendortest.Resolver) (connections.Fence, *[]string) {
	dialed := &[]string{}
	return connections.Fence{
		Resolver: resolver, Roots: fixture.Roots(),
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			*dialed = append(*dialed, address)
			return fixture.Dial(ctx, network, address)
		},
	}, dialed
}

func TestAC34AMailConnectionDialsOnlyItsDeclaredHostAndPortsWithTLSComplete(t *testing.T) {
	fixture := vendortest.NewMail(465,
		vendortest.MailScript{SMTP: connections.TLSImplicit, IMAP: connections.TLSImplicit}, mailHost)
	fence, dialed := mailFence(fixture, vendortest.NewResolver().Answer(mailHost, "203.0.113.25"))
	table := mailTable()
	endpoint := table.Connections[mailConn].Mail.SMTP
	secured, err := table.DialTLS(context.Background(), fence, mailConn, endpoint)
	if err != nil {
		t.Fatal(err)
	}
	if !secured.ConnectionState().HandshakeComplete {
		t.Fatal("the handshake completes before the dial returns")
	}
	_ = secured.Close()
	if door := table.DoorOf(mailConn); door.Scheme != "mail" || len(door.Ports) != 2 {
		t.Fatalf("a mail connection's door is its two declared ports, got %+v", door)
	}
	refusals := map[string]connections.Endpoint{
		"an undeclared port": {Host: mailHost, Port: 25, TLS: connections.TLSImplicit},
		"an undeclared host": {Host: "smtp.other.example", Port: 465, TLS: connections.TLSImplicit},
	}
	for name, wrong := range refusals {
		if _, err := table.DialTLS(context.Background(), fence, mailConn, wrong); !errors.Is(err, connections.ErrFenced) {
			t.Fatalf("%s is fenced, got %v", name, err)
		}
	}
	if _, err := table.DialTCP(context.Background(), fence, "crm", endpoint); !errors.Is(err, connections.ErrFenced) {
		t.Fatalf("an https connection cannot dial mail, got %v", err)
	}
	if len(*dialed) != 1 || !strings.HasPrefix((*dialed)[0], "203.0.113.25:") {
		t.Fatalf("only the checked address was dialled, got %v", *dialed)
	}
	fixture.Wait()
}

func TestAC34APrivateLoopbackOrRebindingAnswerNeverReachesTheMailServer(t *testing.T) {
	for _, answers := range [][]string{{"10.0.0.7"}, {mailLoopback}, {"203.0.113.25", mailLoopback}} {
		fixture := vendortest.NewMail(465, vendortest.MailScript{SMTP: connections.TLSImplicit}, mailHost)
		resolver := vendortest.NewResolver().Answer(mailHost, answers...)
		fence, dialed := mailFence(fixture, resolver)
		table := mailTable()
		endpoint := table.Connections[mailConn].Mail.SMTP
		secured, err := table.DialTLS(context.Background(), fence, mailConn, endpoint)
		if len(answers) == 1 {
			if !errors.Is(err, connections.ErrFenced) || len(*dialed) != 0 {
				t.Fatalf("%v is refused before any dial, got %v", answers, err)
			}
			continue
		}
		if err != nil || resolver.Lookups(mailHost) != 1 || (*dialed)[0] != "203.0.113.25:465" {
			t.Fatalf("one lookup pinned to the checked address, got %v, %d lookups, %v", err,
				resolver.Lookups(mailHost), *dialed)
		}
		_ = secured.Close()
		fixture.Wait()
	}
}

func TestAPlaintextServerOrAnUntrustedCertificateFailsTheHandshakeAndIsFenced(t *testing.T) {
	plain := vendortest.NewMail(465, vendortest.MailScript{SMTP: vendortest.MailPlain}, mailHost)
	fence, _ := mailFence(plain, vendortest.NewResolver().Answer(mailHost, "203.0.113.25"))
	table := mailTable()
	endpoint := table.Connections[mailConn].Mail.SMTP
	if _, err := table.DialTLS(context.Background(), fence, mailConn, endpoint); !errors.Is(err, connections.ErrFenced) {
		t.Fatalf("a plaintext server is fenced at the handshake, got %v", err)
	}
	trusted := vendortest.NewMail(465, vendortest.MailScript{SMTP: connections.TLSImplicit}, mailHost)
	fence, _ = mailFence(trusted, vendortest.NewResolver().Answer(mailHost, "203.0.113.25"))
	fence.Roots = plain.Roots()
	if _, err := table.DialTLS(context.Background(), fence, mailConn, endpoint); !errors.Is(err, connections.ErrFenced) {
		t.Fatalf("an untrusted certificate is fenced, got %v", err)
	}
	plain.Wait()
	trusted.Wait()
}
