package vendortest

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"strconv"
	"sync"
)

// The ways the mail fixture starts TLS on a port: at once, by a STARTTLS upgrade, or never, a plaintext server.
const (
	MailImplicit = "implicit"
	MailStartTLS = "starttls"
	MailPlain    = "plain"
)

// MailScript is how the mail fixture behaves: the TLS of each server, whether STARTTLS is offered and completes, and
// whether the answer to a sent message is lost. DataReply, when set, is the answer to a sent message instead of 250,
// and SearchAnswer, when set, is the ids a UID SEARCH answers instead of the stored ones.
type MailScript struct {
	SMTP         string
	IMAP         string
	NoStartTLS   bool
	FailStartTLS bool
	LoseData     bool
	RefuseSignIn bool
	DataReply    string
	SearchAnswer string
	// Tokens are the access tokens an XOAUTH2 sign-in is accepted with; any other is refused with an error challenge.
	Tokens []string
	// TenantAuthOff answers an SMTP XOAUTH2 sign-in as a Microsoft 365 tenant with SMTP AUTH turned off.
	TenantAuthOff bool
}

// Auth is one sign-in the fixture received, and whether TLS was complete when it came.
type Auth struct {
	Protocol string
	TLS      bool
	Username string
	Password string
	// Mechanism is XOAUTH2 for a token sign-in, whose user is Username and whose token is Password; empty otherwise.
	Mechanism string
}

// Delivery is one message the SMTP fixture accepted: its envelope and its text.
type Delivery struct {
	From string
	To   []string
	Data string
}

// Mail is the scripted SMTP and IMAP fixture on in-memory connections, with the fixture certificate, a mailbox of
// messages by UID, and a record of every sign-in, delivery, IMAP command and flag change.
type Mail struct {
	config   *tls.Config
	roots    *x509.CertPool
	smtpPort int

	mu         sync.Mutex
	script     MailScript
	auths      []Auth
	deliveries []Delivery
	commands   []string
	flagged    []string
	mailbox    [][2]string
	waiting    sync.WaitGroup
}

// NewMail makes a mail fixture whose certificate is valid for each host named. A dial to smtpPort reaches its SMTP
// server and a dial to any other port its IMAP server.
func NewMail(smtpPort int, script MailScript, hosts ...string) *Mail {
	certificate, roots := certify(hosts)
	return &Mail{
		config: &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12},
		roots:  roots, smtpPort: smtpPort, script: script,
	}
}

// Roots is the pool that trusts the fixture's certificate.
func (m *Mail) Roots() *x509.CertPool {
	return m.roots
}

// Store puts a message in the mailbox under a UID.
func (m *Mail) Store(uid int, raw string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mailbox = append(m.mailbox, [2]string{strconv.Itoa(uid), raw})
}

// Dial connects to the SMTP or the IMAP server by the port of the address and serves the connection.
func (m *Mail) Dial(_ context.Context, _, address string) (net.Conn, error) {
	client, server := connected(nil)
	_, port, _ := net.SplitHostPort(address)
	m.waiting.Add(1)
	go func() {
		defer m.waiting.Done()
		defer func() { _ = server.Close() }()
		if port == strconv.Itoa(m.smtpPort) {
			m.serveSMTP(server)
			return
		}
		m.serveIMAP(server)
	}()
	return client, nil
}

// Wait returns once every connection served has ended.
func (m *Mail) Wait() {
	m.waiting.Wait()
}

func (m *Mail) record(change func(*Mail)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	change(m)
}

func (m *Mail) current() MailScript {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.script
}

// Auths lists every sign-in received.
func (m *Mail) Auths() []Auth {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Auth(nil), m.auths...)
}

// Deliveries lists every message accepted.
func (m *Mail) Deliveries() []Delivery {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Delivery(nil), m.deliveries...)
}

// Commands lists every IMAP command received after sign-in, LOGIN's arguments left out.
func (m *Mail) Commands() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.commands...)
}

// Flagged lists every UID whose flags a command changed: a FETCH of BODY[] that sets Seen, or a STORE.
func (m *Mail) Flagged() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.flagged...)
}

func (m *Mail) secure(conn net.Conn) (net.Conn, bool) {
	secured := tls.Server(conn, m.config)
	if secured.HandshakeContext(context.Background()) != nil {
		return nil, false
	}
	return secured, true
}
