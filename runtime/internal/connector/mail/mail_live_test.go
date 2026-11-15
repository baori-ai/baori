package mail_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

func modes() []string { return []string{connections.TLSImplicit, connections.TLSStartTLS} }

func TestAC31SearchAndReadOpenTheMailboxWithExamineAndFetchWithPeekOverBothTLSModes(t *testing.T) {
	for _, mode := range modes() {
		r := newRig(t, endpoints(mode, mode), vendortest.MailScript{SMTP: mode, IMAP: mode})
		storeTwo(r.fixture)
		listed, err := r.run("search-mail", map[string]any{fromField: adaAddress})
		if err != nil {
			t.Fatalf("%s: search: %v", mode, err)
		}
		messages, _ := listed.(map[string]any)["messages"].([]any)
		if len(messages) != 2 || messages[0].(map[string]any)["id"] != "2" {
			t.Fatalf("%s: the newest message first, got %v", mode, listed)
		}
		read, err := r.run("read-mail", map[string]any{"id": "1"})
		if err != nil {
			t.Fatalf("%s: read: %v", mode, err)
		}
		got, _ := read.(map[string]any)
		if got["subject"] != "Quote" || !strings.Contains(got["text"].(string), "café beans") {
			t.Fatalf("%s: read-mail gives headers and decoded text, got %v", mode, got)
		}
		readOnly(t, mode, r)
	}
}

func readOnly(t *testing.T, mode string, r *rig) {
	t.Helper()
	commands := strings.Join(r.fixture.Commands(), "\n")
	if !strings.Contains(commands, `EXAMINE "INBOX"`) || strings.Contains(commands, "SELECT") ||
		!strings.Contains(commands, "BODY.PEEK[]") || len(r.fixture.Flagged()) != 0 {
		t.Fatalf("%s: reads are EXAMINE and BODY.PEEK only, got %q and flags %v", mode, commands, r.fixture.Flagged())
	}
	if !strings.Contains(commands, `UID SEARCH FROM "`+adaAddress+`"`) {
		t.Fatalf("%s: the search key is written from the plain field, got %q", mode, commands)
	}
}

func TestAC32SendMailSendsTheComposedMessageOnceFromTheConnectionsFixedAddress(t *testing.T) {
	for _, mode := range modes() {
		r := newRig(t, endpoints(mode, mode), vendortest.MailScript{SMTP: mode, IMAP: mode})
		answer, err := r.run("send-mail", map[string]any{
			"to": []any{adaAddress}, subjectField: "Your quote", fieldBody: "Here is the quote.",
		})
		if err != nil {
			t.Fatalf("%s: send: %v", mode, err)
		}
		sent := r.fixture.Deliveries()
		if len(sent) != 1 || !strings.HasPrefix(sent[0].From, "FROM:<"+fixedFrom+">") ||
			!strings.Contains(sent[0].Data, "From: "+fixedFrom) || !strings.Contains(sent[0].Data, "Your quote") {
			t.Fatalf("%s: one message from the fixed address, got %+v", mode, sent)
		}
		if answer.(map[string]any)[fromField] != fixedFrom {
			t.Fatalf("%s: the answer names the fixed sender, got %v", mode, answer)
		}
		auths := r.fixture.Auths()
		if len(auths) != 1 || !auths[0].TLS {
			t.Fatalf("%s: AUTH came once and only over TLS, got %+v", mode, auths)
		}
	}
}

func TestAC33ALostAnswerAfterDataIsUnknownAndNeverSentAgain(t *testing.T) {
	r := newRig(t, endpoints(connections.TLSImplicit, connections.TLSImplicit),
		vendortest.MailScript{SMTP: connections.TLSImplicit, IMAP: connections.TLSImplicit, LoseData: true})
	_, err := r.run("send-mail", map[string]any{"to": []any{adaAddress}, subjectField: "Hi", fieldBody: "Hello"})
	var failure *connector.Failure
	if err == nil || errors.As(err, &failure) || !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("a lost answer after DATA is an unknown outcome, a plain error that parks, got %v", err)
	}
	if got := len(r.fixture.Deliveries()); got != 1 {
		t.Fatalf("the message is sent once and not again, got %d", got)
	}
}

func TestAC30EveryConnectionWithoutCompletedVerifiedTLSIsRefusedBeforeAnyCredential(t *testing.T) {
	plainScript := vendortest.MailScript{SMTP: vendortest.MailPlain, IMAP: vendortest.MailPlain}
	cases := map[string]struct {
		declared string
		script   vendortest.MailScript
	}{
		"a plaintext server": {connections.TLSImplicit, plainScript},
		"no STARTTLS offered": {connections.TLSStartTLS, vendortest.MailScript{
			SMTP: connections.TLSStartTLS, IMAP: connections.TLSStartTLS, NoStartTLS: true,
		}},
		"a failed STARTTLS": {connections.TLSStartTLS, vendortest.MailScript{
			SMTP: connections.TLSStartTLS, IMAP: connections.TLSStartTLS, FailStartTLS: true,
		}},
		"an untrusted certificate": {connections.TLSImplicit, vendortest.MailScript{
			SMTP: connections.TLSImplicit, IMAP: connections.TLSImplicit,
		}},
	}
	for name, one := range cases {
		r := newRig(t, endpoints(one.declared, one.declared), one.script)
		if name == "an untrusted certificate" {
			r.exec.Source.Fence.Roots = vendortest.NewMail(1, one.script, mailHost).Roots()
		}
		storeTwo(r.fixture)
		_, sendErr := r.run("send-mail", map[string]any{"to": []any{adaAddress}, subjectField: "Hi", fieldBody: "Yo"})
		_, readErr := r.run("search-mail", map[string]any{})
		var failure *connector.Failure
		if !errors.As(sendErr, &failure) || !errors.As(readErr, &failure) {
			t.Fatalf("%s: both are stated refusals, got %v and %v", name, sendErr, readErr)
		}
		if len(r.fixture.Auths()) != 0 || len(r.fixture.Deliveries()) != 0 {
			t.Fatalf("%s: no credential and no message reached the server, got %+v", name, r.fixture.Auths())
		}
	}
}

func TestAC35AnIMAPLiteralOverTheLargestAnswerIsRefused(t *testing.T) {
	r := newRig(t, endpoints(connections.TLSImplicit, connections.TLSImplicit),
		vendortest.MailScript{SMTP: connections.TLSImplicit, IMAP: connections.TLSImplicit})
	r.table.Connections[connection] = withLimit(r.table.Connections[connection], 512)
	r.fixture.Store(9, "Subject: big\r\n\r\n"+strings.Repeat("x", 600))
	_, err := r.run("read-mail", map[string]any{"id": "9"})
	if err == nil || !strings.Contains(err.Error(), "larger than the connection's largest answer") {
		t.Fatalf("an oversized literal is refused, got %v", err)
	}
}

func withLimit(held connections.Connection, limit int64) connections.Connection {
	held.Live = &connections.Live{MaxAnswer: limit}
	return held
}

func TestAC36TheUsernameAndPasswordAppearInNoAnswerErrorOrLog(t *testing.T) {
	r := newRig(t, endpoints(connections.TLSImplicit, connections.TLSImplicit),
		vendortest.MailScript{SMTP: connections.TLSImplicit, IMAP: connections.TLSImplicit})
	r.fixture.Store(3, "Subject: echo "+plantedPass+"\r\n\r\nYour password is "+plantedPass+" and user "+plantedUser)
	seen := []string{r.logs.String()}
	read, err := r.run("read-mail", map[string]any{"id": "3"})
	seen = append(seen, stringOf(read), stringOf(err))
	_, err = r.run("send-mail", map[string]any{"to": []any{"not an address"}, subjectField: "x", fieldBody: "y"})
	seen = append(seen, stringOf(err))
	r.exec.Source.Fence.Roots = nil
	_, err = r.run("search-mail", map[string]any{})
	seen = append(seen, stringOf(err), r.logs.String())
	for _, text := range seen {
		if strings.Contains(text, plantedPass) || strings.Contains(text, plantedUser) {
			t.Fatalf("a mail credential leaked into %q", text)
		}
	}
	if !slices.ContainsFunc(seen, func(text string) bool { return strings.Contains(text, "["+passwordKey+" removed]") }) {
		t.Fatalf("the echoed password is replaced by its key name, got %v", seen)
	}
}
